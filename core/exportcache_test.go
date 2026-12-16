package core

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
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

// exportCachePrefix starts the name of a process's export caches, which
// then carries the process's ID.
const exportCachePrefix = "easel-export-caches-"

// removeStaleExportCaches removes the export caches a run left when it was
// interrupted (a timeout, a Ctrl-C), whose process is gone: the run that
// starts next. One of a process still running is kept.
func removeStaleExportCaches() {
	dirs, _ := filepath.Glob(filepath.Join(os.TempDir(), exportCachePrefix+"*"))
	for _, dir := range dirs {
		pid, _, _ := strings.Cut(strings.TrimPrefix(filepath.Base(dir), exportCachePrefix), "-")
		if n, err := strconv.Atoi(pid); err == nil && n > 0 && processAlive(n) {
			continue
		}
		_ = os.RemoveAll(dir)
	}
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
// run timed out or interrupted) are removed by the next run; those of a
// process still running, and of this one, are kept.
func TestStaleExportCachesGo(t *testing.T) {
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Skip("no true command")
	}
	gone := cmd.Process.Pid
	stale := filepath.Join(os.TempDir(), fmt.Sprintf("%s%d-test", exportCachePrefix, gone))
	alive := filepath.Join(os.TempDir(), fmt.Sprintf("%s%d-test", exportCachePrefix, os.Getpid()))
	for _, dir := range []string{stale, alive} {
		if err := os.MkdirAll(filepath.Join(dir, "go-build"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	defer func() { _ = os.RemoveAll(alive) }()
	removeStaleExportCaches()
	if _, err := os.Stat(stale); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the caches of process %d, gone, are still there: %v", gone, err)
	}
	if _, err := os.Stat(alive); err != nil {
		t.Errorf("the caches of this process were removed: %v", err)
	}
}
