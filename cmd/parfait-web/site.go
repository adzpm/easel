package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

// site is the http.Handler of the built site: the files of one directory,
// read-only, GET and HEAD only. "/" is index.html; any other address is the
// file of that name or a plain 404. Neither the editor nor the core routes by
// path, so nothing falls back to index.html: a stale page that asks for a
// hashed file a deploy removed must see 404 (web/src/lib/core.ts says
// "parfait was updated" on it), not a page of HTML.
type site struct {
	root *os.Root
	log  *slog.Logger

	mu    sync.Mutex
	etags map[string]etag
}

// etag is the ETag of a file, remembered with the size and the time of the
// file it was computed from.
type etag struct {
	size  int64
	mod   time.Time
	value string
}

// newSite serves the directory dir. Every file is opened through an os.Root,
// so no path, however it is encoded, reaches a file outside dir. It fails
// unless dir holds a readable index.html: a site that would answer every
// address with 404 or 500 must not start.
func newSite(dir string, log *slog.Logger) (*site, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}

	s := &site{root: root, log: log, etags: map[string]etag{}}

	f, info, err := s.open(indexFile)
	if err == nil {
		_, err = s.etag(indexFile, f, info)
		_ = f.Close()
	}

	if err != nil {
		_ = root.Close()

		return nil, fmt.Errorf("%s in %s: %w", indexFile, dir, err)
	}

	return s, nil
}

func (s *site) Close() error {
	return s.root.Close()
}

const (
	healthPath = "/healthz"
	indexFile  = "index.html"
)

// The headers of every answer, errors included. Strict-Transport-Security
// without includeSubDomains: that would bind every other host of the domain.
// The Content-Security-Policy restricts only framing, plugins and <base>; a
// policy for scripts and styles needs changes to index.html first.
var securityHeaders = [][2]string{
	{"Strict-Transport-Security", "max-age=31536000"},
	{"X-Content-Type-Options", "nosniff"},
	{"X-Frame-Options", "DENY"},
	{"Referrer-Policy", "strict-origin-when-cross-origin"},
	{"Cross-Origin-Opener-Policy", "same-origin"},
	{"Cross-Origin-Resource-Policy", "same-origin"},
	{"Permissions-Policy", "usb=(), camera=(), microphone=(), geolocation=()"},
	{"Content-Security-Policy", "frame-ancestors 'none'; object-src 'none'; base-uri 'self'"},
}

func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	for _, kv := range securityHeaders {
		h.Set(kv[0], kv[1])
	}

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.Set("Allow", "GET, HEAD")
		http.Error(w, "405 method not allowed", http.StatusMethodNotAllowed)

		return
	}

	if r.URL.Path == healthPath {
		h.Set("Content-Type", "text/plain; charset=utf-8")
		h.Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)

		if r.Method != http.MethodHead {
			_, _ = io.WriteString(w, "ok\n")
		}

		return
	}

	name, ok := fileName(r.URL.Path)
	if !ok {
		http.NotFound(w, r)

		return
	}

	f, info, err := s.open(name)
	if errors.Is(err, errNotServed) {
		http.NotFound(w, r)

		return
	}

	if err != nil {
		s.fail(w, name, err)

		return
	}
	defer func() { _ = f.Close() }()

	tag, err := s.etag(name, f, info)
	if err != nil {
		s.fail(w, name, err)

		return
	}

	// Set before ServeContent, which then neither sniffs the type nor reads
	// the file to find it.
	h.Set("Content-Type", contentType(name))
	h.Set("ETag", tag)

	http.ServeContent(&cacheWriter{ResponseWriter: w, value: cacheControl("/" + name)}, r, "", info.ModTime(), f)
}

// fail answers 500 for a file that is there but cannot be read, and logs the
// file and the error, nothing of the request.
func (s *site) fail(w http.ResponseWriter, name string, err error) {
	s.log.Error("cannot serve a file", "file", name, "error", err)
	http.Error(w, "500 internal server error", http.StatusInternalServerError)
}

// fileName maps the request path to the name of a file under the root: "/"
// to index.html, "/a/b" to "a/b". A path that is not in its clean form (a
// trailing slash, "//", "." or ".." segments: browsers never send those for
// this site's files) and a path with a segment that starts with a dot are not
// names of files the site serves.
func fileName(p string) (string, bool) {
	if p == "/" {
		return indexFile, true
	}

	if !strings.HasPrefix(p, "/") || path.Clean(p) != p || strings.Contains(p, "/.") || strings.IndexByte(p, 0) >= 0 {
		return "", false
	}

	return p[1:], true
}

// errNotServed is the error of a name that is not a file the site serves: it
// answers 404.
var errNotServed = errors.New("not a file of the site")

// open opens the regular file name. A name that does not exist, a directory
// (no listings), and a symlink anywhere on the way (the build makes none, so
// one is not the site's) are errNotServed; any other error, such as a file
// that cannot be read, is returned as it is.
func (s *site) open(name string) (*os.File, os.FileInfo, error) {
	segs := strings.Split(name, "/")
	for i := range segs {
		info, err := s.root.Lstat(strings.Join(segs[:i+1], "/"))
		if err != nil {
			return nil, nil, notServed(err)
		}

		last := i == len(segs)-1
		if info.Mode()&fs.ModeSymlink != 0 || (!last && !info.IsDir()) || (last && !info.Mode().IsRegular()) {
			return nil, nil, errNotServed
		}
	}

	f, err := s.root.Open(name)
	if err != nil {
		return nil, nil, notServed(err)
	}

	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errNotServed
	}

	if err != nil {
		_ = f.Close()

		return nil, nil, err
	}

	return f, info, nil
}

// notServed turns the errors that mean "no such file" into errNotServed.
func notServed(err error) error {
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || errors.Is(err, syscall.ENAMETOOLONG) {
		return errNotServed
	}

	return err
}

// etag is a strong ETag from the content of the file, so revalidation does not
// depend on the file times an image build leaves (which some builds set to a
// fixed date). It is computed once per file and kept while the file's size
// and time stay the same.
func (s *site) etag(name string, f *os.File, info os.FileInfo) (string, error) {
	s.mu.Lock()
	e, ok := s.etags[name]
	s.mu.Unlock()

	if ok && e.size == info.Size() && e.mod.Equal(info.ModTime()) {
		return e.value, nil
	}

	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return "", err
	}

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}

	e = etag{size: info.Size(), mod: info.ModTime(), value: `"` + hex.EncodeToString(sum.Sum(nil)[:16]) + `"`}

	s.mu.Lock()
	s.etags[name] = e
	s.mu.Unlock()

	return e.value, nil
}

const (
	immutable = "public, max-age=31536000, immutable"
	noCache   = "no-cache"
)

// The files whose names hold a hash of their content never change under that
// name: Vite's output in assets/ ("index-Edr7ym4x.js",
// "JetBrainsMono-Bold-D4WEaHbo.woff2") and the core in core/
// ("parfait.fb4075cb3332f1e7.wasm.gz", "wasm_exec.0c949f4996f9a896.js",
// written by web/scripts/build-wasm.mjs). Everything else, index.html first,
// is revalidated on every use.
var immutableFiles = []*regexp.Regexp{
	regexp.MustCompile(`^/assets/[^/]+-[A-Za-z0-9_-]{8,}\.(?:js|css|woff2?|ttf|svg|png)$`),
	regexp.MustCompile(`^/core/[a-z_]+\.[0-9a-f]{16}\.(?:wasm\.gz|js)$`),
}

// cacheControl is the Cache-Control of the file at p, on a successful answer.
func cacheControl(p string) string {
	for _, re := range immutableFiles {
		if re.MatchString(p) {
			return immutable
		}
	}

	return noCache
}

// The types of the files the site ships and a few it may ship one day: the
// runtime image has no MIME database, and nosniff makes a wrong type fatal for
// scripts and styles. A .gz file is sent as it is, as application/gzip, without
// Content-Encoding: the editor inflates the core itself.
var contentTypes = map[string]string{
	".html":        "text/html; charset=utf-8",
	".js":          "text/javascript; charset=utf-8",
	".mjs":         "text/javascript; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".json":        "application/json",
	".webmanifest": "application/manifest+json",
	".txt":         "text/plain; charset=utf-8",
	".wasm":        "application/wasm",
	".gz":          "application/gzip",
	".woff2":       "font/woff2",
	".woff":        "font/woff",
	".ttf":         "font/ttf",
	".svg":         "image/svg+xml",
	".png":         "image/png",
	".webp":        "image/webp",
	".ico":         "image/x-icon",
}

func contentType(name string) string {
	if t, ok := contentTypes[strings.ToLower(path.Ext(name))]; ok {
		return t
	}

	return "application/octet-stream"
}

// cacheWriter adds Cache-Control to a successful answer (2xx, 304) only: a
// 404 cached for a year would outlive the file's arrival, and a 412 or 416 is
// about one request.
type cacheWriter struct {
	http.ResponseWriter
	value string
	wrote bool
}

func (w *cacheWriter) WriteHeader(code int) {
	if !w.wrote {
		w.wrote = true

		if code >= 200 && code < 300 || code == http.StatusNotModified {
			w.Header().Set("Cache-Control", w.value)
		}
	}

	w.ResponseWriter.WriteHeader(code)
}

func (w *cacheWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}

	return w.ResponseWriter.Write(b)
}

// ReadFrom keeps the sendfile path of the underlying writer for whole files.
func (w *cacheWriter) ReadFrom(r io.Reader) (int64, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}

	return io.Copy(w.ResponseWriter, r)
}

func (w *cacheWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
