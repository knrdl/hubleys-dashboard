package logos

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// --- findInDir tests ---

func TestFindInDir_ExactBase(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "grafana.svg"), []byte("svg"), 0644)
	_ = os.WriteFile(filepath.Join(dir, "grafana.png"), []byte("png"), 0644)

	got := findInDir(dir, "grafana.svg")
	if got != filepath.Join(dir, "grafana.svg") {
		t.Errorf("findInDir(grafana.svg) = %q, want grafana.svg path", got)
	}
}

func TestFindInDir_NameWithoutExt(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "grafana.svg"), []byte("svg"), 0644)

	got := findInDir(dir, "grafana")
	if got != filepath.Join(dir, "grafana.svg") {
		t.Errorf("findInDir(grafana) = %q, want grafana.svg path", got)
	}
}

func TestFindInDir_NotFound(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "grafana.svg"), []byte("svg"), 0644)

	got := findInDir(dir, "nonexistent")
	if got != "" {
		t.Errorf("findInDir(nonexistent) = %q, want empty", got)
	}
}

func TestFindInDir_EmptyDir(t *testing.T) {
	dir := t.TempDir()
	got := findInDir(dir, "grafana")
	if got != "" {
		t.Errorf("findInDir on empty dir = %q, want empty", got)
	}
}

func TestFindInDir_NonexistentDir(t *testing.T) {
	got := findInDir("/nonexistent/dir", "grafana")
	if got != "" {
		t.Errorf("findInDir on nonexistent dir = %q, want empty", got)
	}
}

func TestFindInDir_SkipsDirectories(t *testing.T) {
	dir := t.TempDir()
	_ = os.Mkdir(filepath.Join(dir, "grafana"), 0755)

	got := findInDir(dir, "grafana")
	if got != "" {
		t.Errorf("findInDir should skip directories, got %q", got)
	}
}

// --- Handler tests ---

func TestHandler_ServesFromLogosDir(t *testing.T) {
	logosDir := t.TempDir()
	fallbackDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(logosDir, "custom.png"), []byte("custom-png-data"), 0644)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /logo/{slug}", Handler(logosDir, fallbackDir))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/logo/custom", nil)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", ct)
	}
	if body := rec.Body.String(); body != "custom-png-data" {
		t.Errorf("body = %q, want custom-png-data", body)
	}
}

func TestHandler_ServesFromLogosDirWithExt(t *testing.T) {
	logosDir := t.TempDir()
	fallbackDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(logosDir, "custom.png"), []byte("custom-png-data"), 0644)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /logo/{slug}", Handler(logosDir, fallbackDir))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/logo/custom.png", nil)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if body := rec.Body.String(); body != "custom-png-data" {
		t.Errorf("body = %q, want custom-png-data", body)
	}
}

func TestHandler_LogosDirTakesPrecedence(t *testing.T) {
	logosDir := t.TempDir()
	fallbackDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(logosDir, "grafana.svg"), []byte("custom-grafana"), 0644)
	_ = os.WriteFile(filepath.Join(fallbackDir, "grafana.svg"), []byte("fallback-grafana"), 0644)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /logo/{slug}", Handler(logosDir, fallbackDir))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/logo/grafana", nil)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if body := rec.Body.String(); body != "custom-grafana" {
		t.Errorf("body = %q, want custom-grafana (logos dir should take precedence)", body)
	}
}

func TestHandler_FallbackToDefaultDir(t *testing.T) {
	logosDir := t.TempDir()
	fallbackDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(fallbackDir, "grafana.svg"), []byte("fallback-svg-data"), 0644)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /logo/{slug}", Handler(logosDir, fallbackDir))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/logo/grafana", nil)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/svg+xml" {
		t.Errorf("Content-Type = %q, want image/svg+xml", ct)
	}
	if body := rec.Body.String(); body != "fallback-svg-data" {
		t.Errorf("body = %q, want fallback-svg-data", body)
	}
}

func TestHandler_FallbackWithExt(t *testing.T) {
	logosDir := t.TempDir()
	fallbackDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(fallbackDir, "grafana.svg"), []byte("fallback-svg-data"), 0644)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /logo/{slug}", Handler(logosDir, fallbackDir))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/logo/grafana.svg", nil)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/svg+xml" {
		t.Errorf("Content-Type = %q, want image/svg+xml", ct)
	}
}

func TestHandler_NotFound(t *testing.T) {
	logosDir := t.TempDir()
	fallbackDir := t.TempDir()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /logo/{slug}", Handler(logosDir, fallbackDir))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/logo/nonexistent-xyz", nil)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", ct)
	}
}

func TestHandler_EmptySlug(t *testing.T) {
	logosDir := t.TempDir()
	fallbackDir := t.TempDir()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /logo/{slug}", Handler(logosDir, fallbackDir))

	// /logo/ doesn't match the route pattern (empty segment) — mux returns 404
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/logo/", nil)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d (mux should not match empty slug)", rec.Code, http.StatusNotFound)
	}
}

func TestHandler_DotSlug(t *testing.T) {
	logosDir := t.TempDir()
	fallbackDir := t.TempDir()

	handler := Handler(logosDir, fallbackDir)

	// Test the handler directly with dot slugs (bypassing mux)
	for _, slug := range []string{".", ".."} {
		t.Run(slug, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/logo/x", nil)
			req.SetPathValue("slug", slug)
			handler(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("slug %q: status = %d, want %d", slug, rec.Code, http.StatusBadRequest)
			}
		})
	}
}

func TestHandler_DotSlugViaMux(t *testing.T) {
	logosDir := t.TempDir()
	fallbackDir := t.TempDir()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /logo/{slug}", Handler(logosDir, fallbackDir))

	// URL-encoded .. bypasses mux path cleaning
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/logo/%2E%2E", nil)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestHandler_EmptyFallbackDir(t *testing.T) {
	logosDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(logosDir, "custom.png"), []byte("data"), 0644)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /logo/{slug}", Handler(logosDir, ""))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/logo/custom", nil)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/logo/grafana", nil)
	mux.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d (no fallback dir configured)", rec2.Code, http.StatusNotFound)
	}
}

func TestHandler_NonexistentFallbackDir(t *testing.T) {
	logosDir := t.TempDir()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /logo/{slug}", Handler(logosDir, "/nonexistent/fallback"))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/logo/grafana", nil)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestHandler_DirectoryTraversalBlocked(t *testing.T) {
	logosDir := t.TempDir()
	fallbackDir := t.TempDir()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /logo/{slug}", Handler(logosDir, fallbackDir))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/logo/../../../etc/passwd", nil)
	mux.ServeHTTP(rec, req)

	if rec.Code == http.StatusOK {
		t.Error("directory traversal attempt should not return 200")
	}
	if strings.Contains(rec.Body.String(), "root:") {
		t.Error("directory traversal leaked /etc/passwd contents")
	}
}

func TestHandler_SvgContentType(t *testing.T) {
	logosDir := t.TempDir()
	fallbackDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(fallbackDir, "traefik.svg"), []byte("svg-data"), 0644)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /logo/{slug}", Handler(logosDir, fallbackDir))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/logo/traefik", nil)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/svg+xml" {
		t.Errorf("Content-Type = %q, want image/svg+xml", ct)
	}
}

func TestHandler_PngContentType(t *testing.T) {
	logosDir := t.TempDir()
	fallbackDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(fallbackDir, "adguard.png"), []byte("png-data"), 0644)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /logo/{slug}", Handler(logosDir, fallbackDir))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/logo/adguard", nil)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", ct)
	}
}

// TestFindInDir_NonImageIgnored guards the security fix: only image
// extensions are servable — a stray non-image file (e.g. .html, which
// would be served as text/html from the app's origin) must neither match
// nor shadow a real logo of the same name.
func TestFindInDir_NonImageIgnored(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "evil.html"), []byte("<script>alert(1)</script>"), 0644)
	_ = os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("text"), 0644)

	for _, slug := range []string{"evil.html", "evil", "notes.txt", "notes"} {
		if got := findInDir(dir, slug); got != "" {
			t.Errorf("findInDir(%q) = %q, want empty (non-image files are not servable)", slug, got)
		}
	}

	// A non-image must not shadow a real logo of the same name.
	_ = os.WriteFile(filepath.Join(dir, "grafana.txt"), []byte("text"), 0644)
	_ = os.WriteFile(filepath.Join(dir, "grafana.svg"), []byte("svg"), 0644)
	if got := findInDir(dir, "grafana"); got != filepath.Join(dir, "grafana.svg") {
		t.Errorf("findInDir(grafana) = %q, want grafana.svg (txt must not shadow)", got)
	}
}

// TestHandler_ServesOnlyImages exercises the full handler: an image is
// served, a non-image file 404s even when the slug matches it exactly.
func TestHandler_ServesOnlyImages(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "logo.svg"), []byte("<svg/>"), 0644)
	_ = os.WriteFile(filepath.Join(dir, "evil.html"), []byte("<script>alert(1)</script>"), 0644)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /logo/{slug}", Handler(dir, ""))

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/logo/logo.svg", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("image logo: status = %d, want 200", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/logo/evil.html", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("non-image logo: status = %d, want 404", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "alert") {
		t.Error("non-image content must not be served")
	}
}

// --- caching tests ---

// TestHandler_CacheValidators guards the caching scheme (user decision:
// Last-Modified + max-age=0/stale-while-revalidate, no ETag): the response
// carries the file-mtime Last-Modified and the SWR Cache-Control policy
// (instant stale-serve + background revalidation; the original max-age=3600
// let Firefox serve logos from cache without ever sending a conditional
// request), conditional requests via If-Modified-Since answer 304, and no
// ETag is set (If-None-Match plays no role).
func TestHandler_CacheValidators(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "logo.svg"), []byte("svg-data"), 0644)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /logo/{slug}", Handler(dir, ""))

	get := func(headers map[string]string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/logo/logo", nil)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		mux.ServeHTTP(rec, req)
		return rec
	}

	rec := get(nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if etag := rec.Header().Get("ETag"); etag != "" {
		t.Errorf("ETag = %q, want none (user decision: Last-Modified + SWR policy)", etag)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != logoCacheControl {
		t.Errorf("Cache-Control = %q, want %q", cc, logoCacheControl)
	}
	lastMod := rec.Header().Get("Last-Modified")
	if lastMod == "" {
		t.Fatal("missing Last-Modified")
	}

	mtime, err := http.ParseTime(lastMod)
	if err != nil {
		t.Fatalf("unparseable Last-Modified %q: %v", lastMod, err)
	}
	rec = get(map[string]string{"If-Modified-Since": mtime.Format(http.TimeFormat)})
	if rec.Code != http.StatusNotModified {
		t.Errorf("If-Modified-Since at mtime: status = %d, want 304", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("304 response must have an empty body, got %d bytes", rec.Body.Len())
	}

	rec = get(map[string]string{"If-Modified-Since": mtime.Add(-time.Hour).Format(http.TimeFormat)})
	if rec.Code != http.StatusOK {
		t.Errorf("If-Modified-Since before mtime: status = %d, want 200", rec.Code)
	}

	if rec := get(map[string]string{"If-None-Match": `"anything"`}); rec.Code != http.StatusOK {
		t.Errorf("If-None-Match without ETag: status = %d, want 200", rec.Code)
	}
}

// TestHandler_LastModifiedTracksMtime proves the validator is the file
// mtime: changing the file (with a newer mtime) moves Last-Modified
// forward, the old date no longer validates (200), and the new date does
// (304).
func TestHandler_LastModifiedTracksMtime(t *testing.T) {
	dir := t.TempDir()
	fpath := filepath.Join(dir, "logo.svg")
	_ = os.WriteFile(fpath, []byte("version-one"), 0644)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /logo/{slug}", Handler(dir, ""))

	get := func(ims string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/logo/logo", nil)
		if ims != "" {
			req.Header.Set("If-Modified-Since", ims)
		}
		mux.ServeHTTP(rec, req)
		return rec
	}

	lastModOne := get("").Header().Get("Last-Modified")
	if lastModOne == "" {
		t.Fatal("missing Last-Modified")
	}
	mtimeOne, err := http.ParseTime(lastModOne)
	if err != nil {
		t.Fatalf("unparseable Last-Modified %q: %v", lastModOne, err)
	}

	// New content with a clearly newer mtime (Chtimes, so the test does
	// not depend on wall-clock timing).
	_ = os.WriteFile(fpath, []byte("version-two"), 0644)
	newer := mtimeOne.Add(2 * time.Hour)
	if err := os.Chtimes(fpath, newer, newer); err != nil {
		t.Fatal(err)
	}

	lastModTwo := get("").Header().Get("Last-Modified")
	if lastModTwo == lastModOne {
		t.Error("Last-Modified did not move after the mtime changed")
	}
	if rec := get(lastModOne); rec.Code != http.StatusOK {
		t.Errorf("old date after mtime change: status = %d, want 200", rec.Code)
	}
	if rec := get(lastModTwo); rec.Code != http.StatusNotModified {
		t.Errorf("new date: status = %d, want 304", rec.Code)
	}
}

// --- serveLogo tests ---

func TestServeLogo_VanishedFile(t *testing.T) {
	// The file disappeared between findInDir and serve: 404, no panic.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/logo/gone.svg", nil)
	serveLogo(rec, req, filepath.Join(t.TempDir(), "gone.svg"))
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestServeLogo_Directory(t *testing.T) {
	// The IsRegular guard: http.ServeFile would render a directory
	// listing for a directory path.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/logo/dir", nil)
	serveLogo(rec, req, t.TempDir())
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "<a href") {
		t.Error("directory listing leaked")
	}
}
