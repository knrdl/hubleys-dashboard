// Package ui contains the HTTP handlers and rendering infrastructure for
// the web UI. This file holds the shared parts: the embedded templates and
// static files, template parsing, translation support for template data,
// the render helper and the static file handler.
package ui

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"hubleys/internal/i18n"
	"hubleys/internal/response"
)

//go:generate go run bundle_css.go
//go:generate go run bundle_js.go
//go:generate go run gen_static_etags.go

//go:embed templates static
var embeddedFS embed.FS

var templates *template.Template

func init() {
	for name := range staticEtags {
		if _, err := fs.Stat(embeddedFS, "static/"+name); err != nil {
			panic("ui: static/" + name + " is in the ETag manifest but missing from the embedded FS — run `go generate ./internal/ui/`")
		}
	}
	if err := fs.WalkDir(embeddedFS, "static", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		name := strings.TrimPrefix(p, "static/")
		if _, ok := staticEtags[name]; !ok {
			panic("ui: static/" + name + " is embedded but missing from the ETag manifest — run `go generate ./internal/ui/`")
		}
		return nil
	}); err != nil {
		panic("ui: cannot walk static: " + err.Error())
	}
	// Collect all template files recursively so templates can be organized
	// into per-feature folders (dashboard/, weather/, clock/, ...).
	// WalkDir is lexically ordered, so the parse order is deterministic.
	var patterns []string
	if err := fs.WalkDir(embeddedFS, "templates", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".html") {
			patterns = append(patterns, path)
		}
		return nil
	}); err != nil {
		panic("ui: cannot walk templates: " + err.Error())
	}
	templates = template.Must(template.New("").Funcs(template.FuncMap{
		"icon": func(name string) (template.HTML, error) {
			var buf strings.Builder
			if err := templates.ExecuteTemplate(&buf, "icon-"+name, nil); err != nil {
				return "", err
			}
			return template.HTML(buf.String()), nil
		},
	}).ParseFS(embeddedFS, patterns...))
}

// localizedData provides translation support for template data structs.
// Embed it and templates can call {{.T "key"}} without passing the language.
// Only localization lives here — page-shell state (URL prefixes, header
// flags) is shellData's job.
type localizedData struct {
	translator *i18n.Translator
	lang       string
}

func newLocalizedData(translator *i18n.Translator, lang string) localizedData {
	return localizedData{translator: translator, lang: lang}
}

func (d localizedData) T(key string) string {
	return d.translator.T(d.lang, key)
}

// shellData carries the page-shell state the shared templates need,
// distinct from localizedData because none of it is localization:
// RelBase prefixes relative URLs for pages nested one level deep ("../"
// for /settings/{page}; the zero value "" fits flat pages), SettingsTabs
// carries the space-separated tab keys for the shell's data-settings-tabs
// attribute, and ShowWeatherNotConfigured selects the header's wrench
// link (details in AGENTS.md).
type shellData struct {
	RelBase      string
	SettingsTabs string
	// ShowWeatherNotConfigured renders the shell header's wrench link to
	// the weather settings (old app: NOT_CONFIGURED) instead of the widget.
	ShowWeatherNotConfigured bool
}

func newShellData() shellData {
	keys := make([]string, len(settingsTabs))
	for i, t := range settingsTabs {
		keys[i] = t.Key
	}
	return shellData{SettingsTabs: strings.Join(keys, " ")}
}

// BgURL makes a root-absolute local URL ( "/background/..." ) relative to
// the page depth for subpath deployments by prefixing RelBase; external
// URLs (https:) pass through unchanged. Used by the shell for the static
// background image's data-bg-url attribute; bg-random.js does the same
// client-side for URLs from localStorage / the /background endpoint.
func (d shellData) BgURL(url string) string {
	if strings.HasPrefix(url, "/") {
		return d.RelBase + strings.TrimPrefix(url, "/")
	}
	return url
}

func render(w http.ResponseWriter, r *http.Request, name string, data any) {
	renderStatus(w, r, http.StatusOK, name, data)
}

// renderStatus is render with an explicit status code. Content-Type is
// set before WriteHeader so securityheaders' cspWriter still adds the
// CSP to the text/html response.
//
// HTML responses carry an ETag (content hash, same quoted sha256[:8]
// format as the static manifest) + Cache-Control: private, no-cache
// (user decision: link prefetching). js/prefetch.js fetches hovered
// same-origin links into the HTTP cache; navigation then revalidates
// with If-None-Match and a 304 reuses the stored body — near-instant
// clicks without stale per-user content (private: HTML is user-specific;
// no-cache: always revalidate). The 304 shortcut applies to 200 renders
// only; error pages always render fully.
func renderStatus(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	var buf strings.Builder
	if err := templates.ExecuteTemplate(&buf, name, data); err != nil {
		response.Error(w, http.StatusInternalServerError, "template error: "+err.Error())
		return
	}
	body := buf.String()
	sum := sha256.Sum256([]byte(body))
	etag := fmt.Sprintf("\"%x\"", sum[:8])
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if status == http.StatusOK && ifNoneMatch(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

// ifNoneMatch reports whether an If-None-Match header matches etag under
// the weak comparison RFC 9110 requires for GET: a comma-separated list
// whose candidates may carry a W/ prefix, with "*" matching any etag.
func ifNoneMatch(header, etag string) bool {
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" || strings.TrimPrefix(candidate, "W/") == etag {
			return true
		}
	}
	return false
}

// buildModTime parses main's ldflags build date (RFC3339) for
// Last-Modified headers; unparseable or empty input yields the zero time,
// which makes ServeContent omit Last-Modified.
func buildModTime(buildDate string) time.Time {
	if t, err := time.Parse(time.RFC3339, buildDate); err == nil {
		return t
	}
	return time.Time{}
}

// staticCacheControl is the shared stale-while-revalidate cache policy
// (user decision, TODO security section) for file responses in this
// package whose content can change at a stable URL: the embedded static
// assets, the admin-configured favicon file and wallpapers (package
// logos mirrors the same policy as logoCacheControl). max-age=0 makes
// every response immediately stale, and stale-while-revalidate=86400
// lets the browser serve the stale copy for up to a day while
// revalidating in the background — instant repeat loads, with updates
// propagating via the ETag/Last-Modified validators within a day.
const staticCacheControl = "max-age=0, stale-while-revalidate=86400"

// StaticHandler serves every embedded file under /static/ with cache
// validators — ETag (build-time manifest) and Last-Modified (build date
// from main) — answering conditional requests with 304. Only manifest
// files are served, everything else 404s (never http.FileServer).
// Rationale and trade-offs: see AGENTS.md.
func StaticHandler(buildDate string) http.Handler {
	modtime := buildModTime(buildDate)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The name is derived exactly like FileServer derives it
		// (path.Clean of the slash-prefixed path after the /static/
		// prefix), so dot-segment forms such as "/static/js/.." — which
		// clean to the root — cannot slip past the map lookup below.
		name := strings.TrimPrefix(path.Clean("/"+strings.TrimPrefix(r.URL.Path, "/static/")), "/")
		if name == "" {
			name = "."
		}

		etag, ok := staticEtags[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		data, err := embeddedFS.ReadFile("static/" + name)
		if err != nil {
			// Unreachable after the init cross-check; fail loudly rather
			// than serve a wrong response.
			response.Error(w, http.StatusInternalServerError, "static asset unreadable")
			return
		}
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", staticCacheControl)
		http.ServeContent(w, r, name, modtime, bytes.NewReader(data))
	})
}
