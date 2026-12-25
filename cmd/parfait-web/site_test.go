package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// The core's files are named after the SHA-256 of their content, as
// web/scripts/build-wasm.mjs names them.
func coreName(base, ext, content string) string {
	sum := sha256.Sum256([]byte(content))

	return "core/" + base + "." + hex.EncodeToString(sum[:8]) + ext
}

var (
	coreWasm    = coreName("parfait", ".wasm.gz", "\x1f\x8bcore")
	glamourWasm = coreName("glamour", ".wasm.gz", "\x1f\x8bglamour")
	coreExec    = coreName("wasm_exec", ".js", "'use strict';")
)

// The manifest of the build below: what Vite hashed.
const testManifest = `{
  "index.html": {
    "file": "assets/index-Edr7ym4x.js",
    "name": "index",
    "src": "index.html",
    "isEntry": true,
    "css": ["assets/index-BD08pyfA.css"],
    "assets": ["assets/JetBrainsMono-Regular-BQaDgvhP.woff2", "assets/JetBrainsMono-BoldItalic-1xQg2cDl.woff2"]
  },
  "src/fonts/JetBrainsMono-Regular.woff2": {"file": "assets/JetBrainsMono-Regular-BQaDgvhP.woff2", "src": "src/fonts/JetBrainsMono-Regular.woff2"},
  "src/fonts/JetBrainsMono-BoldItalic.woff2": {"file": "assets/JetBrainsMono-BoldItalic-1xQg2cDl.woff2", "src": "src/fonts/JetBrainsMono-BoldItalic.woff2"}
}`

// The files of a build like web/dist after npm run wasm and npm run build,
// with a file copied from public/ into assets/ that is not hashed.
var builtFiles = map[string]string{
	"index.html":                                     "<!doctype html><title>parfait</title>",
	".vite/manifest.json":                            testManifest,
	"assets/index-Edr7ym4x.js":                       "console.log('editor')",
	"assets/index-BD08pyfA.css":                      "body{}",
	"assets/JetBrainsMono-Regular-BQaDgvhP.woff2":    "wOF2",
	"assets/JetBrainsMono-BoldItalic-1xQg2cDl.woff2": "wOF2",
	"assets/my-background.png":                       "\x89PNG",
	coreWasm:                                         "\x1f\x8bcore",
	glamourWasm:                                      "\x1f\x8bglamour",
	coreExec:                                         "'use strict';",
	"core/parfait.0000000000000000.txt":              "not the core's",
	"fonts/OFL.txt":                                  "SIL Open Font License",
	".hidden":                                        "secret",
	"assets/.env":                                    "secret",
}

// writeFiles writes files (name: content) under dir.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()

	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// minimalManifest is the manifest of a build of one script.
const minimalManifest = `{"index.html": {"file": "assets/index-AAAAAAAA.js", "name": "index", "isEntry": true}}`

// minimalSite is the least a site starts with.
var minimalSite = map[string]string{
	"index.html":               "<!doctype html>",
	".vite/manifest.json":      minimalManifest,
	"assets/index-AAAAAAAA.js": "",
}

func newTestSite(t *testing.T) (*site, string) {
	t.Helper()

	dir := t.TempDir()
	writeFiles(t, dir, builtFiles)

	s, err := newSite(dir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = s.Close() })

	return s, dir
}

func do(s http.Handler, method, target string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, http.NoBody)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}

	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)

	return rec
}

func checkSecurityHeaders(t *testing.T, what string, h http.Header) {
	t.Helper()

	for _, kv := range securityHeaders {
		if got := h.Get(kv[0]); got != kv[1] {
			t.Errorf("%s: %s = %q, want %q", what, kv[0], got, kv[1])
		}
	}
}

func TestFiles(t *testing.T) {
	s, _ := newTestSite(t)

	for _, tc := range []struct {
		target, file, ctype, cache string
	}{
		{"/", "index.html", "text/html; charset=utf-8", noCache},
		{"/?smoke=1", "index.html", "text/html; charset=utf-8", noCache},
		{"/index.html", "index.html", "text/html; charset=utf-8", noCache},
		{"/assets/index-Edr7ym4x.js", "assets/index-Edr7ym4x.js", "text/javascript; charset=utf-8", immutable},
		{"/assets/index-BD08pyfA.css", "assets/index-BD08pyfA.css", "text/css; charset=utf-8", immutable},
		{"/assets/JetBrainsMono-BoldItalic-1xQg2cDl.woff2", "assets/JetBrainsMono-BoldItalic-1xQg2cDl.woff2", "font/woff2", immutable},
		{"/" + coreWasm, coreWasm, "application/gzip", immutable},
		{"/" + glamourWasm, glamourWasm, "application/gzip", immutable},
		{"/" + coreExec, coreExec, "text/javascript; charset=utf-8", immutable},
		{"/fonts/OFL.txt", "fonts/OFL.txt", "text/plain; charset=utf-8", noCache},
		// copied from public/, not hashed, though the name looks it
		{"/assets/my-background.png", "assets/my-background.png", "image/png", noCache},
		{"/core/parfait.0000000000000000.txt", "core/parfait.0000000000000000.txt", "text/plain; charset=utf-8", noCache},
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := do(s, method, tc.target)
			what := method + " " + tc.target

			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status %d, want 200", what, rec.Code)
			}

			h := rec.Header()
			if got := h.Get("Content-Type"); got != tc.ctype {
				t.Errorf("%s: Content-Type %q, want %q", what, got, tc.ctype)
			}

			if got := h.Get("Cache-Control"); got != tc.cache {
				t.Errorf("%s: Cache-Control %q, want %q", what, got, tc.cache)
			}

			if h.Get("Content-Encoding") != "" {
				t.Errorf("%s: Content-Encoding %q, want none", what, h.Get("Content-Encoding"))
			}

			if h.Get("ETag") == "" || h.Get("Last-Modified") == "" {
				t.Errorf("%s: ETag %q, Last-Modified %q: want both", what, h.Get("ETag"), h.Get("Last-Modified"))
			}

			want := builtFiles[tc.file]
			if method == http.MethodHead {
				want = ""
			}

			if got := rec.Body.String(); got != want {
				t.Errorf("%s: body %q, want %q", what, got, want)
			}

			checkSecurityHeaders(t, what, h)
		}
	}
}

func TestNotFound(t *testing.T) {
	s, dir := newTestSite(t)

	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}

	for link, to := range map[string]string{
		"link.txt":        outside,             // out of the root
		"peek.txt":        ".hidden",           // in the tree, to a dotfile
		"assets/alias.js": "index-Edr7ym4x.js", // in the tree, to a file it serves
		"alias":           "assets",            // a directory
	} {
		if err := os.Symlink(to, filepath.Join(dir, filepath.FromSlash(link))); err != nil {
			t.Fatal(err)
		}
	}

	for _, target := range []string{
		"/nope",
		"/nope.html",
		"/assets/index-AAAAAAAA.js", // a hash a deploy removed: never index.html
		"/assets",                   // directories: no listings
		"/assets/",
		"/core/",
		"/index.html/",
		"//index.html",
		"/./index.html",
		"/fonts/../index.html",
		"/%2e%2e/etc/passwd",
		"/.hidden",
		"/assets/.env",
		"/link.txt", // symlinks are never followed
		"/peek.txt",
		"/assets/alias.js",
		"/alias/index-Edr7ym4x.js",
		"/index.html%2F",   // encoded: a trailing slash
		"/..%2Findex.html", // a dot segment
		"/fonts%2F..%2Findex.html",
		"/index.html%00", // NUL
		"/a%00b",
		"/%5C..%5Cindex.html", // backslashes are not separators
		"/assets%5Cindex-Edr7ym4x.js",
		"/index.html/x",                // a file is not a directory
		"/" + strings.Repeat("a", 300), // a name longer than the system allows
		"/assets/" + strings.Repeat("a/", 3000),
	} {
		rec := do(s, http.MethodGet, target)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", target, rec.Code)
		}

		if got := rec.Header().Get("Cache-Control"); got != "" {
			t.Errorf("%s: Cache-Control %q on a 404", target, got)
		}

		if got := rec.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
			t.Errorf("%s: Content-Type %q, want text/plain", target, got)
		}

		if strings.Contains(rec.Body.String(), "secret") || strings.Contains(rec.Body.String(), "html") {
			t.Errorf("%s: body %q", target, rec.Body.String())
		}

		checkSecurityHeaders(t, target, rec.Header())
	}
}

func TestMethodNotAllowed(t *testing.T) {
	s, _ := newTestSite(t)

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodOptions, "PROPFIND"} {
		for _, target := range []string{"/", "/index.html", "/nope", healthPath} {
			rec := do(s, method, target)
			what := method + " " + target

			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s: status %d, want 405", what, rec.Code)
			}

			if got := rec.Header().Get("Allow"); got != "GET, HEAD" {
				t.Errorf("%s: Allow %q", what, got)
			}

			if got := rec.Header().Get("Cache-Control"); got != "" {
				t.Errorf("%s: Cache-Control %q on a 405", what, got)
			}

			checkSecurityHeaders(t, what, rec.Header())
		}
	}
}

func TestHealthz(t *testing.T) {
	s, _ := newTestSite(t)

	rec := do(s, http.MethodGet, healthPath)
	if rec.Code != http.StatusOK || rec.Body.String() != "ok\n" {
		t.Fatalf("GET /healthz: %d %q", rec.Code, rec.Body.String())
	}

	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control %q, want no-store", got)
	}

	checkSecurityHeaders(t, "/healthz", rec.Header())

	rec = do(s, http.MethodHead, healthPath)
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Fatalf("HEAD /healthz: %d %q", rec.Code, rec.Body.String())
	}
}

func TestConditionalAndRanges(t *testing.T) {
	s, _ := newTestSite(t)

	const js = "/assets/index-Edr7ym4x.js"

	first := do(s, http.MethodGet, js)
	tag, mod := first.Header().Get("ETag"), first.Header().Get("Last-Modified")

	for _, tc := range []struct {
		name   string
		header []string
		status int
		cache  string
	}{
		{"If-None-Match", []string{"If-None-Match", tag}, http.StatusNotModified, immutable},
		{"If-Modified-Since", []string{"If-Modified-Since", mod}, http.StatusNotModified, immutable},
		{"If-None-Match, other", []string{"If-None-Match", `"other"`}, http.StatusOK, immutable},
		{"Range", []string{"Range", "bytes=0-6"}, http.StatusPartialContent, immutable},
		{"Range, unsatisfiable", []string{"Range", "bytes=9999-"}, http.StatusRequestedRangeNotSatisfiable, ""},
		{"If-Match, other", []string{"If-Match", `"other"`}, http.StatusPreconditionFailed, ""},
	} {
		rec := do(s, http.MethodGet, js, tc.header...)
		if rec.Code != tc.status {
			t.Errorf("%s: status %d, want %d", tc.name, rec.Code, tc.status)
		}

		if got := rec.Header().Get("Cache-Control"); got != tc.cache {
			t.Errorf("%s: Cache-Control %q, want %q", tc.name, got, tc.cache)
		}

		checkSecurityHeaders(t, tc.name, rec.Header())
	}

	rec := do(s, http.MethodGet, "/", "If-None-Match", do(s, http.MethodGet, "/").Header().Get("ETag"))
	if rec.Code != http.StatusNotModified || rec.Header().Get("Cache-Control") != noCache {
		t.Errorf("/ revalidated: %d, Cache-Control %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
}

// The ETag follows the content: a build that gives every file the same time
// still gets index.html revalidated when it changes.
func TestETagFollowsContent(t *testing.T) {
	s, dir := newTestSite(t)
	p := filepath.Join(dir, "index.html")
	fixed := time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

	if err := os.Chtimes(p, fixed, fixed); err != nil {
		t.Fatal(err)
	}

	before := do(s, http.MethodGet, "/").Header().Get("ETag")

	if err := os.WriteFile(p, []byte("<!doctype html><title>parfait, new</title>"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.Chtimes(p, fixed, fixed); err != nil {
		t.Fatal(err)
	}

	rec := do(s, http.MethodGet, "/", "If-None-Match", before)
	if rec.Code != http.StatusOK {
		t.Fatalf("changed index.html revalidated with the old ETag: status %d, want 200", rec.Code)
	}

	if after := rec.Header().Get("ETag"); after == before || !strings.HasPrefix(after, `"`) {
		t.Errorf("ETag %q after the change, %q before", after, before)
	}
}

// The immutable files are exactly those the build hashed.
func TestHashedFiles(t *testing.T) {
	s, _ := newTestSite(t)

	want := []string{
		"/assets/JetBrainsMono-BoldItalic-1xQg2cDl.woff2",
		"/assets/JetBrainsMono-Regular-BQaDgvhP.woff2",
		"/assets/index-BD08pyfA.css",
		"/assets/index-Edr7ym4x.js",
		"/" + coreWasm, "/" + coreExec, "/" + glamourWasm,
	}
	sort.Strings(want)

	var out, errs bytes.Buffer
	if err := run(context.Background(), []string{"hashed", "-root", s.root.Name()}, &out, &errs); err != nil {
		t.Fatalf("hashed: %v (%s)", err, errs.String())
	}

	if got := strings.Fields(out.String()); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("hashed files:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	for _, p := range []string{"/", "/index.html", "/fonts/OFL.txt", "/assets/my-background.png", "/.vite/manifest.json", "/assets/nope-AAAAAAAA.js"} {
		if got := s.cacheControl(p); got != noCache {
			t.Errorf("cacheControl(%q) = %q, want no-cache", p, got)
		}
	}
}

// A build whose hashes do not hold does not start.
func TestHashedFilesRefused(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	for name, files := range map[string]map[string]string{
		"no manifest":                 {"index.html": "x"},
		"a manifest that is not JSON": {"index.html": "x", ".vite/manifest.json": "{"},
		"an empty manifest file":      {"index.html": "x", ".vite/manifest.json": ""},
		"a manifest of no entries":    {"index.html": "x", ".vite/manifest.json": "{}"},
		"a null manifest":             {"index.html": "x", ".vite/manifest.json": "null"},
		"a manifest that is a list":   {"index.html": "x", ".vite/manifest.json": "[]"},
		// Vite configured with [name].[ext]: the name looks hashed but is the source's.
		"a manifest file named as its source": {
			"index.html": "x", ".vite/manifest.json": `{"src/my-background.png": {"file": "assets/my-background.png", "src": "src/my-background.png"}}`,
			"assets/my-background.png": "x",
		},
		"a manifest entry without name or source": {
			"index.html": "x", ".vite/manifest.json": `{"a": {"file": "assets/x-AAAAAAAA.js"}}`, "assets/x-AAAAAAAA.js": "x",
		},
		"a manifest file outside assets/": {
			"index.html": "x", ".vite/manifest.json": `{"a": {"file": "index-Edr7ym4x.js", "name": "index"}}`, "index-Edr7ym4x.js": "x",
		},
		"a manifest file that is missing": {
			"index.html": "x", ".vite/manifest.json": `{"a": {"file": "assets/index-Edr7ym4x.js", "name": "index"}}`,
		},
		"a style named otherwise": {
			"index.html": "x", ".vite/manifest.json": `{"a": {"file": "assets/index-Edr7ym4x.js", "name": "index", "css": ["assets/style.css"]}}`,
			"assets/index-Edr7ym4x.js": "x", "assets/style.css": "x",
		},
		"an asset that is no entry of its own": {
			"index.html": "x", ".vite/manifest.json": `{"a": {"file": "assets/index-Edr7ym4x.js", "name": "index", "assets": ["assets/logo.svg"]}}`,
			"assets/index-Edr7ym4x.js": "x", "assets/logo.svg": "x",
		},
		"a core file whose name is not its hash": {
			"index.html": "x", ".vite/manifest.json": minimalManifest, "assets/index-AAAAAAAA.js": "",
			"core/parfait.0123456789abcdef.wasm.gz": "x",
		},
	} {
		dir := t.TempDir()
		writeFiles(t, dir, files)

		if s, err := newSite(dir, log); err == nil {
			_ = s.Close()
			t.Errorf("%s: the site started", name)
		}
	}
}

// The real build, when there is one (npm run wasm && npm run build in web/):
// today every file under assets/ and core/ is hashed, and nothing else is.
func TestCacheControlOfTheBuild(t *testing.T) {
	dist := filepath.Join("..", "..", "web", "dist")
	if _, err := os.Stat(filepath.Join(dist, "index.html")); err != nil {
		t.Skip("no build in web/dist")
	}

	s, err := newSite(dist, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()

	n := 0
	err = filepath.WalkDir(dist, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		rel, err := filepath.Rel(dist, p)
		if err != nil {
			return err
		}

		name := "/" + filepath.ToSlash(rel)
		if strings.HasPrefix(name, "/.vite/") {
			return nil // not served
		}

		want := noCache
		if strings.HasPrefix(name, "/assets/") || strings.HasPrefix(name, "/core/") {
			want = immutable
		}

		if got := s.cacheControl(name); got != want {
			t.Errorf("cacheControl(%q) = %q, want %q", name, got, want)
		}

		if contentType(name) == "application/octet-stream" {
			t.Errorf("contentType(%q): no type for a file the build ships", name)
		}

		n++

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("%d files", n)
}

func TestContentType(t *testing.T) {
	for name, want := range map[string]string{
		"index.html":    "text/html; charset=utf-8",
		"a.js":          "text/javascript; charset=utf-8",
		"a.mjs":         "text/javascript; charset=utf-8",
		"a.css":         "text/css; charset=utf-8",
		"a.json":        "application/json",
		"a.wasm":        "application/wasm",
		"a.wasm.gz":     "application/gzip",
		"a.woff2":       "font/woff2",
		"a.woff":        "font/woff",
		"a.ttf":         "font/ttf",
		"a.svg":         "image/svg+xml",
		"a.png":         "image/png",
		"a.webp":        "image/webp",
		"a.ico":         "image/x-icon",
		"a.txt":         "text/plain; charset=utf-8",
		"a.webmanifest": "application/manifest+json",
		"A.HTML":        "text/html; charset=utf-8",
		"a.unknown":     "application/octet-stream",
		"no-extension":  "application/octet-stream",
	} {
		if got := contentType(name); got != want {
			t.Errorf("contentType(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestMissingRoot(t *testing.T) {
	if _, err := newSite(filepath.Join(t.TempDir(), "missing"), slog.New(slog.NewTextHandler(io.Discard, nil))); err == nil {
		t.Fatal("newSite of a missing directory: no error")
	}
}

// An encoded slash is a slash: the decoded path names the same file.
func TestEncodedSlash(t *testing.T) {
	s, _ := newTestSite(t)

	rec := do(s, http.MethodGet, "/assets%2Findex-Edr7ym4x.js")
	if rec.Code != http.StatusOK || rec.Body.String() != builtFiles["assets/index-Edr7ym4x.js"] {
		t.Fatalf("/assets%%2Findex-Edr7ym4x.js: %d %q", rec.Code, rec.Body.String())
	}
}

// A file that is there but cannot be read answers 500, and the log names the
// file and the error, nothing of the request.
func TestUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}

	s, dir := newTestSite(t)

	var log bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&log, nil))

	if err := os.Chmod(filepath.Join(dir, "fonts", "OFL.txt"), 0); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(filepath.Join(dir, "core"), 0); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, "core"), 0o755) })

	for _, target := range []string{"/fonts/OFL.txt?token=query-secret", "/" + coreExec} {
		rec := do(s, http.MethodGet, target, "Authorization", "header-secret")
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("%s: status %d, want 500", target, rec.Code)
		}

		if got := rec.Header().Get("Cache-Control"); got != "" {
			t.Errorf("%s: Cache-Control %q on a 500", target, got)
		}

		checkSecurityHeaders(t, target, rec.Header())
	}

	out := log.String()
	for _, want := range []string{"file=fonts/OFL.txt", "file=" + coreExec, "permission denied"} {
		if !strings.Contains(out, want) {
			t.Errorf("log %q: no %q", out, want)
		}
	}

	if strings.Contains(out, "secret") {
		t.Errorf("log %q holds what the request sent", out)
	}
}

// The server does not start on a directory without a readable index.html.
func TestStartNeedsIndex(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	dir := t.TempDir()

	writeFiles(t, dir, map[string]string{".vite/manifest.json": minimalManifest, "assets/index-AAAAAAAA.js": ""})

	if _, err := newSite(dir, log); err == nil {
		t.Fatal("newSite without index.html: no error")
	}

	p := filepath.Join(dir, "index.html")
	if err := os.WriteFile(p, []byte("<!doctype html>"), 0o644); err != nil {
		t.Fatal(err)
	}

	s, err := newSite(dir, log)
	if err != nil {
		t.Fatalf("newSite with index.html: %v", err)
	}

	_ = s.Close()

	if os.Geteuid() == 0 {
		return
	}

	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}

	if _, err := newSite(dir, log); err == nil {
		t.Fatal("newSite with an unreadable index.html: no error")
	}
}

// After a rollback the files are older than what a browser cached: the
// browser's If-Modified-Since is later than the file, but its ETag is of the
// newer content, so the answer is the file, not 304.
func TestRollbackRevalidates(t *testing.T) {
	s, dir := newTestSite(t)
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	if err := os.Chtimes(filepath.Join(dir, "index.html"), old, old); err != nil {
		t.Fatal(err)
	}

	rec := do(s, http.MethodGet, "/",
		"If-None-Match", `"of-the-newer-index"`,
		"If-Modified-Since", old.Add(24*time.Hour).Format(http.TimeFormat))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
}
