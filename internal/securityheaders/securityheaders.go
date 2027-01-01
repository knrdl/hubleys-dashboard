// Package securityheaders is the app's security middleware: it sets
// security-related HTTP response headers and enforces CSRF protection on
// state-changing requests. Everything lives in this one file — the package
// is small enough that splitting it would only add indirection.
package securityheaders

import (
	"fmt"
	"net/http"
	"strings"

	"hubleys/internal/response"
)

// CSP is the Content-Security-Policy sent with HTML responses.
// img-src allows https: for OpenWeatherMap icons and random background
// providers, and http: because user-configured tile logos and background
// web URLs may legitimately be plain-http (the old app loaded them);
// connect-src is same-origin only (widget fetches, /search/autocomplete).
// There is deliberately no prefetch-src directive: major browsers do not
// support it (Firefox logs "unknown directive"), and link prefetching
// (js/prefetch.js) falls back to default-src — 'self' here, which covers
// the same-origin targets prefetch.js restricts itself to.
const CSP = "default-src 'self'; " +
	"script-src 'self'; " +
	"style-src 'self'; " +
	"img-src 'self' data: https: http:; " +
	"connect-src 'self'; " +
	"object-src 'none'; " +
	"base-uri 'self'; " +
	"frame-ancestors 'self'; " +
	"form-action 'self' https: http:"

// CSP_SVG is the Content-Security-Policy sent with SVG responses
// (image/svg+xml). An SVG loaded as a document (direct navigation)
// executes its scripts same-origin, and the HTML CSP above does not apply
// to it. Only operator-controlled files can be served as SVG (FAVICON_FILE,
// LOGOS_DIR — uploads and wallpapers reject SVG), but script-src 'none'
// removes that trust assumption entirely (e.g. a poisoned icon pack
// dropped into the logos dir). style-src 'unsafe-inline' keeps styled
// icons rendering on direct navigation; default-src 'none' blocks all
// network fetches. The policy is ignored when the SVG is loaded via <img>
// (image context), so normal logo/favicon rendering is unaffected.
const CSP_SVG = "default-src 'none'; script-src 'none'; style-src 'unsafe-inline'"

// Middleware sets security headers on every response and rejects
// cross-origin state-changing requests (CSRF).
//
// The static headers are set before the CSRF check, so rejected requests
// carry them too. CSP is added by cspWriter for HTML (CSP) and SVG
// (CSP_SVG) content types, so the 403 (application/problem+json) gets no
// CSP.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		if !safeMethod(r.Method) && r.Header.Get("Sec-Fetch-Site") != "same-origin" {
			// The detail names the expected header and value (and what was
			// received) so smoke-testing with curl or pre-Fetch-Metadata
			// browsers (Safari < 16.4) shows why the POST failed
			// (security finding: CSRF 403 without hint). The received
			// value is the client's own header — nothing sensitive.
			response.Error(w, http.StatusForbidden, fmt.Sprintf("cross-origin request blocked: state-changing requests require header Sec-Fetch-Site: same-origin (received: %q)", r.Header.Get("Sec-Fetch-Site")))
			return
		}
		next.ServeHTTP(&cspWriter{ResponseWriter: w}, r)
	})
}

// cspWriter adds the CSP header when the response is committed, but only
// for HTML and SVG content types.
type cspWriter struct {
	http.ResponseWriter
	wroteHeader bool
}

func (w *cspWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.wroteHeader = true
		ct := w.Header().Get("Content-Type")
		switch {
		case strings.HasPrefix(ct, "text/html"):
			w.Header().Set("Content-Security-Policy", CSP)
		case strings.HasPrefix(ct, "image/svg+xml"):
			w.Header().Set("Content-Security-Policy", CSP_SVG)
		}
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *cspWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}

// Unwrap returns the underlying ResponseWriter for http.ResponseController.
func (w *cspWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// safeMethod reports whether the method is safe (read-only) — cross-site
// top-level GETs (links, images) are legitimate and must not be blocked.
func safeMethod(m string) bool {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	}
	return false
}
