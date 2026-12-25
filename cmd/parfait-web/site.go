package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"regexp"
	"sort"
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

	// hashed holds the paths ("/assets/index-Edr7ym4x.js") of the files
	// whose names carry a hash of their content: the immutable ones.
	hashed map[string]bool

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
// unless dir holds a readable index.html (a site that would answer every
// address with 404 or 500 must not start), and unless the hashed files of
// the build prove to be what hashedFiles says.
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

		if err != nil {
			err = fmt.Errorf("%s: %w", indexFile, err)
		}
	} else {
		err = fmt.Errorf("%s: %w", indexFile, err)
	}

	if err == nil {
		var list []string

		list, err = s.hashedFiles()
		s.hashed = map[string]bool{}

		for _, p := range list {
			s.hashed[p] = true
		}
	}

	if err != nil {
		_ = root.Close()

		return nil, fmt.Errorf("%s: %w", dir, err)
	}

	return s, nil
}

// The files whose names carry a hash of their content never change under that
// name, so they are cached for good; nothing else may be. A name pattern
// cannot tell a hash from a word ("my-background.png"), so the list comes
// from what the build hashed:
//
//   - Vite's output, as its manifest (.vite/manifest.json, written by
//     vite build with build.manifest) lists it. Vite names a chunk, its
//     styles and an asset [name]-[hash]: each file must be named after its
//     manifest entry (the chunk's name, or the asset's source file) plus a
//     dash, 8 hash characters and the extension, under assets/. A file named
//     otherwise fails, so a change of Vite's naming cannot make a plain name
//     immutable. Files Vite copies from public/ are not in the manifest and
//     stay no-cache, even under assets/.
//   - The core (web/scripts/build-wasm.mjs): core/<name>.<16 hex>.wasm.gz and
//     .js, whose hex is the start of the SHA-256 of the file. It is checked
//     here; a file with that shape whose content does not match fails.
//
// Without a manifest, or with one that lists nothing, the site does not
// start: a build that lost it would otherwise serve its scripts no-cache
// without anyone noticing.
const viteManifest = ".vite/manifest.json"

// viteName reports whether name is assets/<stem>-<8 hash characters><ext>.
func viteName(name, stem string) bool {
	base, ok := strings.CutPrefix(name, "assets/")
	if !ok || strings.Contains(base, "/") {
		return false
	}

	ext := path.Ext(base)

	return regexp.MustCompile(`^` + regexp.QuoteMeta(stem) + `-[A-Za-z0-9_-]{8}` + regexp.QuoteMeta(ext) + `$`).MatchString(base)
}

var (
	coreHashed = regexp.MustCompile(`^([a-z_]+)\.([0-9a-f]{16})\.(?:wasm\.gz|js)$`)

	errNotHashed = errors.New("is not a file whose name carries a hash of its content")
)

// hashedFiles lists the paths of the files whose names carry a hash of their
// content, sorted, and fails if the build says a file is hashed that is not.
func (s *site) hashedFiles() ([]string, error) {
	raw, err := s.root.ReadFile(viteManifest)
	if err != nil {
		return nil, fmt.Errorf("vite build manifest: %w", err)
	}

	var manifest map[string]struct {
		File   string   `json:"file"`
		Name   string   `json:"name"`
		Src    string   `json:"src"`
		CSS    []string `json:"css"`
		Assets []string `json:"assets"`
	}

	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("%s: %w", viteManifest, err)
	}

	// A build always has the entry of index.html: an empty or null manifest
	// is a broken build, not one that hashed nothing.
	if len(manifest) == 0 {
		return nil, fmt.Errorf("%s lists nothing", viteManifest)
	}

	set := map[string]bool{}

	add := func(name, stem string) error {
		if !viteName(name, stem) {
			return fmt.Errorf("%s lists %s (for %q), which %w", viteManifest, name, stem, errNotHashed)
		}

		f, _, err := s.open(name)
		if err != nil {
			return fmt.Errorf("%s lists %s: %w", viteManifest, name, err)
		}

		_ = f.Close()
		set["/"+name] = true

		return nil
	}

	for key, e := range manifest {
		stem := e.Name
		if stem == "" {
			stem = strings.TrimSuffix(path.Base(e.Src), path.Ext(e.Src))
		}

		if stem == "" || stem == "." {
			return nil, fmt.Errorf("%s: entry %q has no name or source", viteManifest, key)
		}

		if err := add(e.File, stem); err != nil {
			return nil, err
		}

		for _, css := range e.CSS {
			if err := add(css, stem); err != nil {
				return nil, err
			}
		}
	}

	// An asset a chunk uses is an entry of its own, checked above.
	for key, e := range manifest {
		for _, a := range e.Assets {
			if !set["/"+a] {
				return nil, fmt.Errorf("%s: entry %q uses %s, which is no entry of its own", viteManifest, key, a)
			}
		}
	}

	entries, err := fs.ReadDir(s.root.FS(), "core")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	for _, e := range entries {
		m := coreHashed.FindStringSubmatch(e.Name())
		if m == nil || !e.Type().IsRegular() {
			continue
		}

		name := "core/" + e.Name()

		raw, err := s.root.ReadFile(name)
		if err != nil {
			return nil, err
		}

		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:8]) != m[2] {
			return nil, fmt.Errorf("%s: the SHA-256 of its content starts %x: it %w", name, sum[:8], errNotHashed)
		}

		set["/"+name] = true
	}

	list := make([]string, 0, len(set))
	for p := range set {
		list = append(list, p)
	}

	sort.Strings(list)

	return list, nil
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

	http.ServeContent(&cacheWriter{ResponseWriter: w, value: s.cacheControl("/" + name)}, r, "", info.ModTime(), f)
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

// cacheControl is the Cache-Control of the file at p, on a successful answer:
// immutable for a file whose name carries a hash of its content (see
// hashedFiles), no-cache for everything else, index.html first.
func (s *site) cacheControl(p string) string {
	if s.hashed[p] {
		return immutable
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
