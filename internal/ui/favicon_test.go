package ui

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hubleys/internal/envconfig"
	"hubleys/internal/securityheaders"
)

// TestFaviconHandler covers the favicon route: an existing configured
// file is served with its content; a missing or unset file falls back to
// the shipped default (old-app parity: the default icon always exists,
// FAVICON_FILE only overrides it).
func TestFaviconHandler(t *testing.T) {
	dir := t.TempDir()
	iconPath := filepath.Join(dir, "favicon.png")
	if err := os.WriteFile(iconPath, []byte("PNG-DATA"), 0644); err != nil {
		t.Fatal(err)
	}

	h := FaviconHandler(&envconfig.Config{FaviconFile: iconPath}, testBuildDate)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("existing favicon: status = %d, want 200", rec.Code)
	}
	if rec.Body.String() != "PNG-DATA" {
		t.Errorf("body = %q, want PNG-DATA", rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", ct)
	}
	// The configured file is a runtime disk file at a stable URL: the
	// shared SWR policy, with ServeFile's file-mtime Last-Modified and
	// 304 on revalidation (like a logo).
	if cc := rec.Header().Get("Cache-Control"); cc != staticCacheControl {
		t.Errorf("existing favicon: Cache-Control = %q, want staticCacheControl", cc)
	}
	lastMod := rec.Header().Get("Last-Modified")
	if lastMod == "" {
		t.Error("existing favicon: no Last-Modified")
	} else {
		condReq := httptest.NewRequest(http.MethodGet, "/favicon", nil)
		condReq.Header.Set("If-Modified-Since", lastMod)
		condRec := httptest.NewRecorder()
		h.ServeHTTP(condRec, condReq)
		if condRec.Code != http.StatusNotModified {
			t.Errorf("existing favicon revalidation: status = %d, want 304", condRec.Code)
		}
	}

	// Fallback: missing and unset configured files serve the shipped
	// default from the embedded FS, with its build-time ETag and the
	// build date as Last-Modified (like /static/* files).
	defaultIcon, err := embeddedFS.ReadFile("static/favicon.png")
	if err != nil {
		t.Fatalf("embedded default favicon: %v", err)
	}
	buildTime, err := time.Parse(time.RFC3339, testBuildDate)
	if err != nil {
		t.Fatalf("parse testBuildDate: %v", err)
	}
	wantLastModified := buildTime.Format(http.TimeFormat)
	for _, cfg := range []envconfig.Config{
		{FaviconFile: filepath.Join(dir, "missing.png")},
		{},
		{FaviconFile: dir}, // a directory is not a regular file
	} {
		h = FaviconHandler(&cfg, testBuildDate)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon", nil))
		if rec.Code != http.StatusOK {
			t.Errorf("fallback (cfg %+v): status = %d, want 200", cfg, rec.Code)
			continue
		}
		if !bytes.Equal(rec.Body.Bytes(), defaultIcon) {
			t.Errorf("fallback (cfg %+v): body differs from the embedded default", cfg)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
			t.Errorf("fallback Content-Type = %q, want image/png", ct)
		}
		if lm := rec.Header().Get("Last-Modified"); lm != wantLastModified {
			t.Errorf("fallback (cfg %+v): Last-Modified = %q, want %q", cfg, lm, wantLastModified)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != staticCacheControl {
			t.Errorf("fallback (cfg %+v): Cache-Control = %q, want staticCacheControl", cfg, cc)
		}
		etag := rec.Header().Get("ETag")
		if etag == "" {
			t.Errorf("fallback (cfg %+v): no ETag", cfg)
			continue
		}
		// The default is a static asset: revalidation answers 304.
		req := httptest.NewRequest(http.MethodGet, "/favicon", nil)
		req.Header.Set("If-None-Match", etag)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotModified {
			t.Errorf("fallback revalidation: status = %d, want 304", rec.Code)
		}
		// Last-Modified revalidation answers 304 as well.
		req = httptest.NewRequest(http.MethodGet, "/favicon", nil)
		req.Header.Set("If-Modified-Since", wantLastModified)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotModified {
			t.Errorf("fallback If-Modified-Since: status = %d, want 304", rec.Code)
		}
	}

	// An unparseable build date omits Last-Modified (zero modtime).
	h = FaviconHandler(&envconfig.Config{}, "not-a-date")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon", nil))
	if lm := rec.Header().Get("Last-Modified"); lm != "" {
		t.Errorf("unparseable build date: Last-Modified = %q, want none", lm)
	}

	// Any file format works at the extensionless endpoint — an .ico is
	// served with its own Content-Type (user concern: ico vs png).
	icoPath := filepath.Join(dir, "favicon.ico")
	if err := os.WriteFile(icoPath, []byte("ICO-DATA"), 0644); err != nil {
		t.Fatal(err)
	}
	h = FaviconHandler(&envconfig.Config{FaviconFile: icoPath}, testBuildDate)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("ico favicon: status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/vnd.microsoft.icon" {
		t.Errorf("ico Content-Type = %q, want image/vnd.microsoft.icon", ct)
	}

	// A non-image configured file is never served: an .html there would
	// otherwise be same-origin text/html via ServeFile's
	// extension-derived Content-Type (security finding, same hardening
	// as /logo). The handler falls back to the shipped default.
	htmlPath := filepath.Join(dir, "favicon.html")
	upperHTMLPath := filepath.Join(dir, "favicon.HTML") // extension match is case-insensitive
	for _, p := range []string{htmlPath, upperHTMLPath} {
		if err := os.WriteFile(p, []byte("<script>alert(1)</script>"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, cfg := range []envconfig.Config{
		{FaviconFile: htmlPath},
		{FaviconFile: upperHTMLPath},
	} {
		h = FaviconHandler(&cfg, testBuildDate)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon", nil))
		if rec.Code != http.StatusOK {
			t.Errorf("non-image favicon (cfg %+v): status = %d, want 200", cfg, rec.Code)
			continue
		}
		if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
			t.Errorf("non-image favicon (cfg %+v): Content-Type = %q, want image/png (default fallback)", cfg, ct)
		}
		if !bytes.Equal(rec.Body.Bytes(), defaultIcon) {
			t.Errorf("non-image favicon (cfg %+v): body is not the embedded default", cfg)
		}
	}
}

// TestFaviconHandlerWarnsOnUnusedFile covers the log warning when the
// configured favicon file exists but is not served (non-image extension
// or not a regular file): the warning names the file and fires once per
// handler, not per request. A missing file is the normal default case
// (FAVICON_FILE defaults to /data/favicon.png) and stays silent.
func TestFaviconHandlerWarnsOnUnusedFile(t *testing.T) {
	dir := t.TempDir()
	htmlPath := filepath.Join(dir, "favicon.html")
	if err := os.WriteFile(htmlPath, []byte("<html></html>"), 0644); err != nil {
		t.Fatal(err)
	}

	prev := slog.Default()
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(prev)

	h := FaviconHandler(&envconfig.Config{FaviconFile: htmlPath}, testBuildDate)
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200", i, rec.Code)
		}
	}
	out := buf.String()
	if !strings.Contains(out, "favicon file exists but is not used") {
		t.Errorf("no warning logged, got %q", out)
	}
	if !strings.Contains(out, htmlPath) {
		t.Errorf("warning does not name the file %q, got %q", htmlPath, out)
	}
	if n := strings.Count(out, "favicon file exists but is not used"); n != 1 {
		t.Errorf("warning logged %d times for 2 requests, want 1 (warn once per handler)", n)
	}

	// A directory at FAVICON_FILE exists but is not served: warn too.
	buf.Reset()
	h = FaviconHandler(&envconfig.Config{FaviconFile: dir}, testBuildDate)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon", nil))
	if !strings.Contains(buf.String(), "not a regular file") {
		t.Errorf("directory favicon: want warning with reason \"not a regular file\", got %q", buf.String())
	}

	// A missing file is the normal default case: no warning.
	buf.Reset()
	h = FaviconHandler(&envconfig.Config{FaviconFile: filepath.Join(dir, "missing.png")}, testBuildDate)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon", nil))
	if out := buf.String(); out != "" {
		t.Errorf("missing favicon: unexpected log output %q", out)
	}
}

// TestFaviconCSP_SVG guards the SVG hardening end to end: an SVG favicon
// served through the real middleware chain carries securityheaders.CSP_SVG
// (script-src 'none'), so a poisoned operator-supplied svg cannot execute
// scripts on direct navigation. Before the hardening, SVG responses
// carried no CSP at all — the old favicon.go comment claiming the HTML
// CSP covered SVG documents was wrong (CSP attached only to text/html).
func TestFaviconCSP_SVG(t *testing.T) {
	dir := t.TempDir()
	svgPath := filepath.Join(dir, "favicon.svg")
	poisoned := "<svg xmlns='http://www.w3.org/2000/svg'><script>alert(1)</script></svg>"
	if err := os.WriteFile(svgPath, []byte(poisoned), 0644); err != nil {
		t.Fatal(err)
	}

	h := securityheaders.Middleware(FaviconHandler(&envconfig.Config{FaviconFile: svgPath}, testBuildDate))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("svg favicon: status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/svg+xml" {
		t.Fatalf("svg favicon: Content-Type = %q, want image/svg+xml", ct)
	}
	if got := rec.Header().Get("Content-Security-Policy"); got != securityheaders.CSP_SVG {
		t.Errorf("svg favicon: CSP = %q, want %q", got, securityheaders.CSP_SVG)
	}

	// A raster favicon still carries no CSP (only HTML and SVG do).
	pngPath := filepath.Join(dir, "favicon.png")
	if err := os.WriteFile(pngPath, []byte("PNG-DATA"), 0644); err != nil {
		t.Fatal(err)
	}
	h = securityheaders.Middleware(FaviconHandler(&envconfig.Config{FaviconFile: pngPath}, testBuildDate))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon", nil))
	if got := rec.Header().Get("Content-Security-Policy"); got != "" {
		t.Errorf("png favicon: CSP = %q, want none", got)
	}
}
