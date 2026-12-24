package core

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// The exports' builds and vets write to a build cache of the test process,
// made of hard links to the developer's Go build cache and removed when the
// process ends: what the dependencies compiled to is found there, and what
// every export compiles to (about 11 MB each, a few hundred exports a run)
// never reaches the developer's cache, which the go command trims only
// after five days unused.
var exportCaches struct {
	once sync.Once
	dir  string
	env  []string
}

// exportEnv is the environment of a command run on an export: the
// process's build cache, then extra.
func exportEnv(t *testing.T, extra ...string) []string {
	exportCaches.once.Do(func() {
		removeStaleExportCaches()
		dir, err := os.MkdirTemp("", fmt.Sprintf("%s%d-", exportCachePrefix, os.Getpid()))
		if err != nil {
			t.Fatalf("export caches: %v", err)
		}
		exportCaches.dir = dir
		// The mark that this code made the directory: only a directory that
		// holds it is ever removed as stale.
		if err := os.WriteFile(filepath.Join(dir, exportCacheMark), []byte(exportCacheMarkText), 0o644); err != nil {
			t.Fatalf("export caches: %v", err)
		}
		gocache := filepath.Join(dir, "go-build")
		if out, err := exec.Command("go", "env", "GOCACHE").Output(); err == nil {
			linkTree(strings.TrimSpace(string(out)), gocache)
		}
		exportCaches.env = []string{"GOCACHE=" + gocache}
	})
	return append(append(os.Environ(), exportCaches.env...), extra...)
}

// linkTree makes dst a tree of hard links to the files of src, as far as
// it can: what it cannot link is left out (built again when needed).
func linkTree(src, dst string) {
	_ = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if err := os.Link(p, target); err != nil && !errors.Is(err, fs.ErrExist) {
			// Another file system, most likely: nothing more can be linked,
			// and what is missing is built again.
			return filepath.SkipAll
		}
		return nil
	})
}

// exportCachePrefix starts the name of a process's export caches,
// parfait-export-caches-<pid>-<digits> (os.MkdirTemp's), in which
// exportCacheMark marks that this code made it.
const (
	exportCachePrefix   = "parfait-export-caches-"
	exportCacheMark     = "parfait-export-caches"
	exportCacheMarkText = "The export caches of a run of parfait's core tests, removed when it ends.\n"
)

var (
	// exportCacheName is the name of a process's export caches: the
	// process's ID, then os.MkdirTemp's digits.
	exportCacheName = regexp.MustCompile(`^` + exportCachePrefix + `([1-9][0-9]*)-[0-9]+$`)
	// oldExportCacheName is what runs made before the name held the
	// process's ID: os.MkdirTemp's digits only.
	oldExportCacheName = regexp.MustCompile(`^` + exportCachePrefix + `[0-9]+$`)
)

// removeStaleExportCaches removes the export caches a run left when it was
// interrupted (a timeout, a Ctrl-C), whose process is gone: the run that
// starts next. It removes only what such a run made: a directory (not a
// symbolic link) named parfait-export-caches-<pid>-<digits> that holds the
// mark this code writes, of a process that no longer runs; and, from runs
// made before the name held the ID and the mark, a directory named
// parfait-export-caches-<digits> older than a day that holds a Go build
// cache. Anything else whose name starts alike is left alone.
func removeStaleExportCaches() {
	entries, _ := os.ReadDir(os.TempDir())
	for _, e := range entries {
		if stale, _ := staleExportCache(os.TempDir(), e.Name(), time.Now()); stale {
			_ = os.RemoveAll(filepath.Join(os.TempDir(), e.Name()))
		}
	}
}

// staleExportCache tells whether the entry name of dir is export caches to
// remove (see removeStaleExportCaches), and why not when it is not.
func staleExportCache(dir, name string, now time.Time) (bool, string) {
	m, old := exportCacheName.FindStringSubmatch(name), oldExportCacheName.MatchString(name)
	if m == nil && !old {
		return false, "not a name the export caches have"
	}
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return false, "not a directory"
	}
	if old {
		if now.Sub(info.ModTime()) < 24*time.Hour {
			return false, "an old run's, made less than a day ago"
		}
		readme, err := os.ReadFile(filepath.Join(path, "go-build", "README"))
		if err != nil || !strings.HasPrefix(string(readme), "This directory holds cached build artifacts from the Go build system.") {
			return false, "an old run's name without a Go build cache"
		}
		return true, ""
	}
	if pid, err := strconv.Atoi(m[1]); err != nil || processAlive(pid) {
		return false, "of a process that runs"
	}
	mark, err := os.Lstat(filepath.Join(path, exportCacheMark))
	if err != nil || !mark.Mode().IsRegular() {
		return false, "without the mark"
	}
	if text, err := os.ReadFile(filepath.Join(path, exportCacheMark)); err != nil || string(text) != exportCacheMarkText {
		return false, "without the mark"
	}
	return true, ""
}

// processAlive reports whether a process runs: a signal 0 reaches it, or
// it belongs to another user.
func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// removeExportCaches removes the process's export caches.
func removeExportCaches() {
	if exportCaches.dir != "" {
		_ = os.RemoveAll(exportCaches.dir)
	}
}

// TestStaleExportCachesGo: the export caches of a process that is gone (a
// run timed out or interrupted) are removed by the next run, and nothing
// else: those of a process still running, and of this one; whatever is
// not a directory this code made (a file, a symbolic link, a directory
// without the mark, a name that only starts alike); an old run's caches
// younger than a day, or without a Go build cache.
func TestStaleExportCachesGo(t *testing.T) {
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Skip("no true command")
	}
	gone := cmd.Process.Pid
	// This process's caches have the name and the mark (made before
	// TMPDIR changes below: they serve the whole run).
	exportEnv(t)
	if m := exportCacheName.FindStringSubmatch(filepath.Base(exportCaches.dir)); m == nil || m[1] != strconv.Itoa(os.Getpid()) {
		t.Errorf("this process's export caches are named %s", filepath.Base(exportCaches.dir))
	}
	if text, err := os.ReadFile(filepath.Join(exportCaches.dir, exportCacheMark)); err != nil || string(text) != exportCacheMarkText {
		t.Errorf("this process's export caches have no mark: %q, %v", text, err)
	}
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	if os.TempDir() != tmp {
		t.Skip("os.TempDir does not follow TMPDIR here")
	}
	// What the links lead to: a directory that has everything a stale
	// cache has, old enough, outside.
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(outside, "go-build"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{exportCacheMark: exportCacheMarkText, "go-build/README": goBuildReadme} {
		if err := os.WriteFile(filepath.Join(outside, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	long := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(outside, long, long); err != nil {
		t.Fatal(err)
	}
	ours := func(name string) string { return fmt.Sprintf("%s%s", exportCachePrefix, name) }
	type entry struct {
		name    string
		make    string // dir, file, link
		mark    bool   // the mark this code writes
		gobuild bool   // a Go build cache
		days    int    // how old
		removed bool
	}
	entries := []entry{
		{name: ours(fmt.Sprintf("%d-123", gone)), make: "dir", mark: true, gobuild: true, removed: true},
		{name: ours(fmt.Sprintf("%d-124", gone)), make: "dir", gobuild: true},
		{name: ours(fmt.Sprintf("%d-125", os.Getpid())), make: "dir", mark: true, gobuild: true},
		{name: ours(fmt.Sprintf("%d-126", os.Getppid())), make: "dir", mark: true, gobuild: true},
		{name: ours(fmt.Sprintf("%d-127", gone)), make: "link"},
		{name: ours(fmt.Sprintf("%d-128", gone)), make: "file"},
		{name: ours(fmt.Sprintf("%d-12x", gone)), make: "dir", mark: true, gobuild: true},
		{name: ours(fmt.Sprintf("%d-129-more", gone)), make: "dir", mark: true, gobuild: true},
		{name: ours(fmt.Sprintf("%d-", gone)), make: "dir", mark: true, gobuild: true},
		{name: ours(fmt.Sprintf("0%d-130", gone)), make: "dir", mark: true, gobuild: true},
		{name: ours("notes.txt"), make: "file"},
		{name: ours("link"), make: "link"},
		{name: ours("4123"), make: "dir", gobuild: true, days: 2, removed: true},
		{name: ours("4124"), make: "dir", gobuild: true},
		{name: ours("4125"), make: "dir", days: 2},
		{name: ours("4126"), make: "link"},
		{name: "parfait-export-caches", make: "dir", mark: true, gobuild: true, days: 2},
	}
	for _, e := range entries {
		path := filepath.Join(tmp, e.name)
		switch e.make {
		case "file":
			if err := os.WriteFile(path, []byte("notes"), 0o644); err != nil {
				t.Fatal(err)
			}
		case "link":
			if err := os.Symlink(outside, path); err != nil {
				t.Fatal(err)
			}
		case "dir":
			if err := os.MkdirAll(filepath.Join(path, "data"), 0o755); err != nil {
				t.Fatal(err)
			}
			if e.mark {
				if err := os.WriteFile(filepath.Join(path, exportCacheMark), []byte(exportCacheMarkText), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if e.gobuild {
				if err := os.MkdirAll(filepath.Join(path, "go-build", "00"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(path, "go-build", "README"), []byte(goBuildReadme), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
		if e.days > 0 && e.make != "link" {
			then := time.Now().Add(-time.Duration(e.days) * 24 * time.Hour)
			if err := os.Chtimes(path, then, then); err != nil {
				t.Fatal(err)
			}
		}
	}
	why := map[string]string{}
	for _, e := range entries {
		_, why[e.name] = staleExportCache(tmp, e.name, time.Now())
	}
	removeStaleExportCaches()
	for _, e := range entries {
		_, err := os.Lstat(filepath.Join(tmp, e.name))
		switch {
		case e.removed && !errors.Is(err, fs.ErrNotExist):
			t.Errorf("%s (%s) is still there: %v", e.name, e.make, err)
		case !e.removed && err != nil:
			t.Errorf("%s (%s) was removed, which must be left alone (%s): %v", e.name, e.make, why[e.name], err)
		}
	}
	if _, err := os.Stat(filepath.Join(outside, exportCacheMark)); err != nil {
		t.Errorf("the links' target lost a file: %v", err)
	}
}

// goBuildReadme is the README of a Go build cache.
const goBuildReadme = "This directory holds cached build artifacts from the Go build system.\nRun \"go clean -cache\" if the directory is getting too large.\n"
