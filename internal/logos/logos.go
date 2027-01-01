package logos

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"hubleys/internal/response"
)

// Handler returns an http.HandlerFunc that serves logo files by name.
// It first searches logosDir (user-provided), then fallbackDir (shipped defaults).
// If fallbackDir is empty or doesn't exist, only logosDir is searched.
//
// The slug matches either the full filename (e.g. "grafana.svg") or
// just the name without extension (e.g. "grafana" matches grafana.svg,
// grafana.png, etc.). The first match in directory order wins.
func Handler(logosDir, fallbackDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		slug := r.PathValue("slug")
		if slug == "" || slug == "." || slug == ".." {
			response.Error(w, http.StatusBadRequest, "invalid logo name")
			return
		}
		filename := path.Base(slug) // sanitize against directory traversal

		if fpath := findInDir(logosDir, filename); fpath != "" {
			serveLogo(w, r, fpath)
			return
		}

		if fallbackDir != "" {
			if fpath := findInDir(fallbackDir, filename); fpath != "" {
				serveLogo(w, r, fpath)
				return
			}
		}

		response.Error(w, http.StatusNotFound, "logo not found")
	}
}

// logoCacheControl is the Cache-Control header for served logos (user
// decision). max-age=0 makes every logo immediately stale, and
// stale-while-revalidate=86400 lets the browser serve the stale copy
// instantly while revalidating in the background for up to a day:
// instant loads, 304s still happen (as background revalidations), and a
// changed logo propagates within one page load. History: the original
// max-age=3600 marked logos fresh for an hour, so Firefox never sent a
// conditional request at all (no 304s, changed logos stale for an hour);
// no-cache fixed that but blocked every load on a round trip per logo.
// Browsers without stale-while-revalidate support fall back to plain
// max-age=0 semantics — blocking revalidation, same as no-cache.
// Mirrors staticCacheControl in package ui for the embedded assets.
const logoCacheControl = "max-age=0, stale-while-revalidate=86400"

// serveLogo serves one logo file via http.ServeFile.
//
// Missing files 404 here with the app's problem+json format; a file
// vanishing between this stat and ServeFile's own open yields
// ServeFile's plain-text 404 instead.
func serveLogo(w http.ResponseWriter, r *http.Request, fpath string) {
	fi, err := os.Stat(fpath)
	if err != nil || !fi.Mode().IsRegular() {
		response.Error(w, http.StatusNotFound, "logo not found")
		return
	}
	w.Header().Set("Cache-Control", logoCacheControl)
	http.ServeFile(w, r, fpath)
}

// logoImageExtensions are the servable logo file extensions — images
// only (security finding): a stray .html in the logos dir would be
// served as text/html from the app's origin (stored XSS). svg and ico
// are allowed: logos are operator-provided files, and SVG responses
// carry securityheaders.CSP_SVG (script-src 'none').
var logoImageExtensions = map[string]bool{
	".png":  true,
	".jpg":  true,
	".jpeg": true,
	".webp": true,
	".gif":  true,
	".avif": true,
	".svg":  true,
	".ico":  true,
}

// findInDir searches dir for a file matching filename.
// A match occurs when either the full base name (with extension) or
// the name without extension equals filename. Only files with an image
// extension are considered — non-images are invisible, so they can
// neither be served nor shadow a real logo of the same name.
// Returns the full path to the match, or "" if not found.
func findInDir(dir, filename string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		base := e.Name()
		if !logoImageExtensions[strings.ToLower(filepath.Ext(base))] {
			continue
		}
		name := strings.TrimSuffix(base, filepath.Ext(base))
		if base == filename || name == filename {
			return filepath.Join(dir, base)
		}
	}
	return ""
}
