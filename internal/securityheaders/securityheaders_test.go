package securityheaders

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStaticHeadersOnAllResponses(t *testing.T) {
	handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/search/autocomplete", nil))

	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("Referrer-Policy = %q, want no-referrer", got)
	}
	if got := rec.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Errorf("X-Frame-Options = %q, want SAMEORIGIN (clickjacking fallback)", got)
	}
	if got := rec.Header().Get("Content-Security-Policy"); got != "" {
		t.Errorf("CSP should not be set on JSON responses, got %q", got)
	}
}

func TestCSPOnHTMLResponses(t *testing.T) {
	for _, writeExplicitHeader := range []bool{false, true} {
		handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if writeExplicitHeader {
				w.WriteHeader(http.StatusOK)
			}
			_, _ = w.Write([]byte("<html></html>"))
		}))

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

		if got := rec.Header().Get("Content-Security-Policy"); got != CSP {
			t.Errorf("writeExplicitHeader=%v: CSP = %q, want %q", writeExplicitHeader, got, CSP)
		}
	}
}

func TestCSPOnSVGResponses(t *testing.T) {
	// SVG loaded as a document executes scripts same-origin; it must
	// carry the restrictive CSP_SVG, not the HTML CSP and not nothing.
	for _, writeExplicitHeader := range []bool{false, true} {
		handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/svg+xml")
			if writeExplicitHeader {
				w.WriteHeader(http.StatusOK)
			}
			_, _ = w.Write([]byte("<svg xmlns='http://www.w3.org/2000/svg'></svg>"))
		}))

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x.svg", nil))

		if got := rec.Header().Get("Content-Security-Policy"); got != CSP_SVG {
			t.Errorf("writeExplicitHeader=%v: CSP = %q, want %q", writeExplicitHeader, got, CSP_SVG)
		}
	}
}

func TestCSP_SVGDirectives(t *testing.T) {
	for _, directive := range []string{"default-src 'none'", "script-src 'none'", "style-src 'unsafe-inline'"} {
		if !strings.Contains(CSP_SVG, directive) {
			t.Errorf("CSP_SVG missing directive %q", directive)
		}
	}
	// No script source may be allowed — not even 'self' (the HTML CSP's
	// script-src 'self' must not leak into the SVG policy).
	if strings.Contains(CSP_SVG, "script-src 'self'") {
		t.Error("CSP_SVG must not allow same-origin scripts")
	}
}

func TestCSPNotOnOtherContentTypes(t *testing.T) {
	for _, ct := range []string{"application/json", "application/problem+json", "text/css", "text/javascript", "image/png"} {
		handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", ct)
			_, _ = w.Write([]byte("x"))
		}))

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))

		if got := rec.Header().Get("Content-Security-Policy"); got != "" {
			t.Errorf("Content-Type %q: CSP should not be set, got %q", ct, got)
		}
	}
}

func TestCSPDirectives(t *testing.T) {
	for _, directive := range []string{
		"default-src 'self'",
		"script-src 'self'",
		"style-src 'self'",
		"img-src 'self' data: https: http:",
		"connect-src 'self'",
		"object-src 'none'",
		"base-uri 'self'",
		"frame-ancestors 'self'",
		"form-action 'self' https: http:",
	} {
		if !strings.Contains(CSP, directive) {
			t.Errorf("CSP missing directive %q", directive)
		}
	}
	if strings.Contains(CSP, "unsafe-inline") {
		t.Error("CSP must not contain 'unsafe-inline'")
	}
	if strings.Contains(CSP, "prefetch-src") {
		t.Error("CSP must not contain 'prefetch-src' — unsupported by major browsers (Firefox logs an unknown-directive warning); same-origin prefetch falls back to default-src 'self'")
	}
}

// --- CSRF ---

// TestCSRF covers the decision table through Middleware: safe methods pass
// untouched; unsafe methods pass only with Sec-Fetch-Site: same-origin —
// same-site, cross-site, none, absent, and case variants all reject, and
// the Origin header is no longer consulted at all.
func TestCSRF(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := Middleware(next)

	tests := []struct {
		name    string
		method  string
		headers map[string]string
		want    int
	}{
		{"GET without headers passes", http.MethodGet, nil, http.StatusNoContent},
		{"GET with Sec-Fetch-Site cross-site passes (safe method)", http.MethodGet, map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusNoContent},
		{"HEAD passes", http.MethodHead, nil, http.StatusNoContent},
		{"POST without headers fails closed", http.MethodPost, nil, http.StatusForbidden},
		{"PUT without headers fails closed", http.MethodPut, nil, http.StatusForbidden},
		{"DELETE without headers fails closed", http.MethodDelete, nil, http.StatusForbidden},
		{"POST with Sec-Fetch-Site same-origin passes", http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-origin"}, http.StatusNoContent},
		{"PUT with Sec-Fetch-Site same-origin passes", http.MethodPut, map[string]string{"Sec-Fetch-Site": "same-origin"}, http.StatusNoContent},
		{"POST with Sec-Fetch-Site same-site rejected", http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-site"}, http.StatusForbidden},
		{"POST with Sec-Fetch-Site cross-site rejected", http.MethodPost, map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"POST with Sec-Fetch-Site none rejected", http.MethodPost, map[string]string{"Sec-Fetch-Site": "none"}, http.StatusForbidden},
		{"POST with Sec-Fetch-Site SAME-ORIGIN rejected (case-sensitive)", http.MethodPost, map[string]string{"Sec-Fetch-Site": "SAME-ORIGIN"}, http.StatusForbidden},
		{"POST with same-origin metadata passes regardless of Origin header", http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "http://evil.com"}, http.StatusNoContent},
		{"POST with same-origin metadata and Origin null passes", http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "null"}, http.StatusNoContent},
		{"POST with matching Origin but no fetch metadata rejected (Origin not consulted)", http.MethodPost, map[string]string{"Origin": "http://example.com"}, http.StatusForbidden},
		{"POST with matching Referer but no fetch metadata rejected", http.MethodPost, map[string]string{"Referer": "http://example.com/x"}, http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "http://example.com/settings/system", nil)
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

// TestCSRFRejectKeepsStaticHeaders pins the ordering inside Middleware:
// the static security headers are set before the CSRF check, so rejected
// requests carry them too (but no CSP — the 403 is problem+json, not HTML).
func TestCSRFRejectKeepsStaticHeaders(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	rec := httptest.NewRecorder()
	Middleware(next).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "http://example.com/settings/system", nil))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff on the 403", got)
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("Referrer-Policy = %q, want no-referrer on the 403", got)
	}
	if got := rec.Header().Get("Content-Security-Policy"); got != "" {
		t.Errorf("CSP = %q, want none on the problem+json 403", got)
	}
}

// TestCspWriterUnwrap guards the http.ResponseController compatibility
// path: Unwrap must return the underlying writer so controllers (e.g.
// Flush) reach it.
func TestCspWriterUnwrap(t *testing.T) {
	rec := httptest.NewRecorder()
	cw := &cspWriter{ResponseWriter: rec}
	if cw.Unwrap() != http.ResponseWriter(rec) {
		t.Error("Unwrap() did not return the underlying ResponseWriter")
	}
}

// TestCSRFRejectHint guards the security fix for the hint-less 403: the
// problem detail must name the expected header and value (and what was
// received) so curl smoke tests and pre-Fetch-Metadata browsers can see
// why the state-changing request failed.
func TestCSRFRejectHint(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := Middleware(next)

	// No header at all (curl smoke test): the hint names the requirement.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "http://example.com/settings/system", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"Sec-Fetch-Site", "same-origin"} {
		if !strings.Contains(body, want) {
			t.Errorf("403 detail missing %q: %s", want, body)
		}
	}

	// Wrong value: the received value is echoed for debuggability.
	req := httptest.NewRequest(http.MethodPost, "http://example.com/settings/system", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "cross-site") {
		t.Errorf("403 detail should echo the received value: %s", rec.Body.String())
	}
}
