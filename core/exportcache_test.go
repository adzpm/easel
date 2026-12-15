package core

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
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
		dir, err := os.MkdirTemp("", "easel-export-caches-")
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

// removeExportCaches removes the process's export caches.
func removeExportCaches() {
	if exportCaches.dir != "" {
		_ = os.RemoveAll(exportCaches.dir)
	}
}
