package ui

import (
	"bytes"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"hubleys/internal/envconfig"
	"hubleys/internal/response"
)

// FaviconHandler serves the admin-configured favicon file
// (GET /favicon, env FAVICON_FILE), falling back to the shipped default
// (static/favicon.png, embedded) when the configured file is unset,
// missing, not a regular file or not an image (see faviconMimes). A file
// that exists but is not served logs a warning once per process (a
// missing file is the normal default case and stays silent).
// Old-app parity: its startup hook copied FAVICON_FILE over the shipped
// static/favicon.png only when the file existed, so a default icon was
// always served. The endpoint is extensionless so the URL never
// mismatches the file format (png, ico, svg, ...); Content-Type comes
// from the faviconMimes allowlist (configured file) or the .png name
// (embedded default) — never from http.ServeFile's extension-derived
// lookup, so an admin-pointed .html can not be served as same-origin
// text/html (security finding, same hardening as /logo and the
// wallpapers). The port serves the configured file directly at this
// URL (user decision) rather than copying it into the static dir as the
// old app did on startup. The configured file carries the shared SWR
// cache policy (staticCacheControl) with ServeFile's file-mtime
// Last-Modified, so it revalidates like a logo. The embedded default
// carries the build-time ETag + the shared static cache policy
// (staticCacheControl) like every other static asset, with
// Last-Modified from main's build date (buildModTime), so it
// revalidates like /static/* files.
func FaviconHandler(envCfg *envconfig.Config, buildDate string) http.HandlerFunc {
	modtime := buildModTime(buildDate)
	var warned atomic.Bool
	return func(w http.ResponseWriter, r *http.Request) {
		path := envCfg.FaviconFile
		if path != "" {
			info, err := os.Stat(path)
			if err == nil {
				if !info.Mode().IsRegular() {
					warnUnusedFavicon(&warned, path, "not a regular file")
					serveDefaultFavicon(w, r, modtime)
					return
				}
				ext := strings.ToLower(filepath.Ext(path))
				mime, ok := faviconMimes[ext]
				if !ok {
					// Not an image extension: the file is never served
					// (an .html here would be same-origin text/html via
					// ServeFile's extension-derived Content-Type), so
					// fall back to the shipped default like a missing
					// file.
					warnUnusedFavicon(&warned, path, "extension "+ext+" is not an allowed image type")
					serveDefaultFavicon(w, r, modtime)
					return
				}
				// Runtime disk file at a stable URL (the admin can
				// replace it in place): the shared SWR policy, the
				// allowlisted Content-Type (ServeFile keeps a header that
				// is already set) and ServeFile's file-mtime
				// Last-Modified, answering conditional requests with 304.
				w.Header().Set("Content-Type", mime)
				w.Header().Set("Cache-Control", staticCacheControl)
				http.ServeFile(w, r, path)
				return
			}
		}
		serveDefaultFavicon(w, r, modtime)
	}
}

// warnUnusedFavicon logs once per handler that the configured favicon
// file exists but is not served, so the default is used instead. The
// warning fires only once: /favicon is requested per page load and a
// per-request warning would spam the log.
func warnUnusedFavicon(warned *atomic.Bool, path, reason string) {
	if warned.CompareAndSwap(false, true) {
		slog.Warn("favicon file exists but is not used, serving the default favicon", "path", path, "reason", reason)
	}
}

// faviconMimes maps the allowed favicon file extensions (lowercased,
// with dot) to their Content-Type — images only (security finding, same
// hardening as logoImageExtensions in internal/logos): the endpoint is
// extensionless, so a non-image admin-pointed file must never reach
// http.ServeFile, whose extension-derived Content-Type would serve an
// .html as same-origin text/html (stored XSS). svg and ico are allowed:
// the favicon is an operator-provided file, and SVG responses carry
// securityheaders.CSP_SVG (script-src 'none'), so even a poisoned svg
// cannot execute scripts when navigated to directly.
var faviconMimes = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".webp": "image/webp",
	".gif":  "image/gif",
	".avif": "image/avif",
	".svg":  "image/svg+xml",
	".ico":  "image/vnd.microsoft.icon",
}

// serveDefaultFavicon serves the shipped default favicon from the
// embedded FS with its build-time ETag and the build date as
// Last-Modified (the init cross-check guarantees the file and its
// manifest entry exist).
func serveDefaultFavicon(w http.ResponseWriter, r *http.Request, modtime time.Time) {
	data, err := embeddedFS.ReadFile("static/favicon.png")
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "default favicon unreadable")
		return
	}
	w.Header().Set("ETag", staticEtags["favicon.png"])
	w.Header().Set("Cache-Control", staticCacheControl)
	http.ServeContent(w, r, "favicon.png", modtime, bytes.NewReader(data))
}
