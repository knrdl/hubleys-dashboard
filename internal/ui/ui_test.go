package ui

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"hubleys/internal/calendar"
	"hubleys/internal/envconfig"
	"hubleys/internal/httpclient/httpcache"
	"hubleys/internal/i18n"
	"hubleys/internal/sysconfig"
	"hubleys/internal/user"
	"hubleys/internal/userconfig"
	"hubleys/internal/weather"
)

// testBuildDate is the RFC3339 build date passed to StaticHandler in
// tests (main passes its ldflags -X main.BuildDate value).
const testBuildDate = "2026-01-02T15:04:05Z"

// readStatic returns an embedded static file (path relative to static/).
func readStatic(t *testing.T, name string) string {
	t.Helper()
	data, err := embeddedFS.ReadFile("static/" + name)
	if err != nil {
		t.Fatalf("cannot read static/%s: %v", name, err)
	}
	return string(data)
}

// cssBundleNames lists the fixed-name CSS group files emitted by
// bundle_css.go (manifest keys, i.e. paths relative to static/).
// Keep in sync with groups in bundle_css.go and the templates.
var cssBundleNames = []string{"css/common.min.css", "css/dashboard.min.css", "css/clock.min.css", "css/stopwatch.min.css", "css/timer.min.css", "css/weather.min.css", "css/calendar.min.css", "css/settings.min.css", "css/error.min.css"}

func TestTemplatesParse(t *testing.T) {
	if templates == nil {
		t.Fatal("templates not initialized")
	}
	for _, name := range []string{"head-open", "head-close", "page-body-open", "page-foot", "dashboard", "settings-head"} {
		if templates.Lookup(name) == nil {
			t.Errorf("template %q not found", name)
		}
	}
}

func TestStaticFS(t *testing.T) {
	h := StaticHandler(testBuildDate)
	if h == nil {
		t.Fatal("StaticHandler returned nil")
	}
}

// TestStaticAssetsServed exercises every asset in the build-time manifest:
// each must answer 200 with its manifest ETag and the exact embedded
// content. The handler joins etag (manifest) and content (embedded FS)
// per request, so this guards both halves of the join for every file.
func TestStaticAssetsServed(t *testing.T) {
	h := StaticHandler(testBuildDate)
	for name, etag := range staticEtags {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/"+name, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200", name, rec.Code)
			continue
		}
		if got := rec.Header().Get("ETag"); got != etag {
			t.Errorf("%s: ETag = %q, want manifest value %q", name, got, etag)
		}
		if rec.Body.String() != readStatic(t, name) {
			t.Errorf("%s: served body differs from the embedded file", name)
		}
	}
	for _, name := range cssBundleNames {
		if _, ok := staticEtags[name]; !ok {
			t.Errorf("manifest lacks CSS bundle %s", name)
		}
	}
}

// TestStaticEtagsMatchContent guards the build-time ETag manifest against
// stale hashes: editing a static file without re-running go generate
// leaves the manifest's ETag for the OLD content in place, and the server
// would answer 304 (use your cached copy) for the NEW content. init
// cross-checks file existence in both directions but never hashes at
// startup, so this test recomputes the hashes and compares.
func TestStaticEtagsMatchContent(t *testing.T) {
	for name, etag := range staticEtags {
		sum := sha256.Sum256([]byte(readStatic(t, name)))
		want := fmt.Sprintf("\"%x\"", sum[:8])
		if etag != want {
			t.Errorf("%s: manifest etag = %s, content hashes to %s — run `go generate ./internal/ui/`", name, etag, want)
		}
	}
}

// TestStaticSourcesNotServed guards that CSS and JS sources live outside
// the embed FS (AGENTS.md): only the generated *.min.css / *.min.js files
// are embedded and served. The readable sources (css/*.css and js/*.js
// next to the bundle tools) and legacy bundle paths (plain names,
// top-level paths) must 404.
func TestStaticSourcesNotServed(t *testing.T) {
	h := StaticHandler(testBuildDate)
	for _, path := range []string{
		"/static/css/base.css",
		"/static/css/layout.css",
		"/static/css/background.css",
		"/static/js/theme.js",
		"/static/js/widgets.js",
		"/static/css/common.css",
		"/static/common.css",
		"/static/settings.css",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: status = %d, want 404 (CSS sources and legacy paths are not served)", path, rec.Code)
		}
	}
}

// TestHiddenAttributeRuleInBundle guards the [hidden] { display: none
// !important } rule from css/base.css in the minified bundle: without it,
// class-based display rules (e.g. .settings-message's flex) override the
// UA stylesheet's [hidden] styling and the weather settings page's
// geolocation error banner renders permanently instead of staying hidden
// until settings-weather.js shows it.
func TestHiddenAttributeRuleInBundle(t *testing.T) {
	bundle := readStatic(t, "css/common.min.css") // css/base.css is bundled into it
	// Minified form — the bundle keeps a space before !important.
	if !strings.Contains(bundle, "[hidden]{display:none !important}") {
		t.Error("CSS bundle lacks [hidden]{display:none !important} — the hidden attribute loses to class display rules (weather geolocation error banner would show by default)")
	}
}

// TestNoHiddenClassUsage enforces the user preference (AGENTS.md) that
// show/hide state uses the HTML [hidden] attribute, never a .hidden
// class. Scans three sources:
//   - templates: no class attribute may contain the token "hidden"
//     (template actions are normalized to spaces first, so conditional
//     classes like class="foo{{if x}} hidden{{end}}" are still caught;
//     .settings-hidden and aria-hidden do not match);
//   - JS: no classList call may pass the "hidden" token. Scans the
//     sources in js/ on disk — they live outside the embed FS, so the
//     embedded FS only holds the minified files;
//   - CSS: no .hidden class selector (comments stripped; [hidden]
//     attribute selectors and .settings-hidden do not match). Scans the
//     sources in css/ on disk — same reasoning.
func TestNoHiddenClassUsage(t *testing.T) {
	classAttrRe := regexp.MustCompile(`class\s*=\s*"([^"]*)"`)
	templateCommentRe := regexp.MustCompile(`(?s){{/\*.*?\*/}}`)

	err := fs.WalkDir(embeddedFS, "templates", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}
		data, err := embeddedFS.ReadFile(path)
		if err != nil {
			return err
		}
		src := templateCommentRe.ReplaceAllString(string(data), "")
		for _, m := range classAttrRe.FindAllStringSubmatch(src, -1) {
			normalized := strings.NewReplacer("{{", " ", "}}", " ").Replace(m[1])
			for _, tok := range strings.Fields(normalized) {
				if tok == "hidden" {
					t.Errorf("%s: class attribute contains the forbidden .hidden class token", path)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk templates: %v", err)
	}

	jsRe := regexp.MustCompile(`classList\.[a-zA-Z]+\(\s*['"]hidden['"]`)
	err = fs.WalkDir(os.DirFS("js"), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".js") {
			return nil
		}
		data, err := fs.ReadFile(os.DirFS("js"), path)
		if err != nil {
			return err
		}
		if m := jsRe.FindString(string(data)); m != "" {
			t.Errorf("%s: classList call with the forbidden \"hidden\" class: %s", path, m)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk js: %v", err)
	}

	cssSelectorRe := regexp.MustCompile(`\.hidden\b`)
	cssCommentRe := regexp.MustCompile(`(?s)/\*.*?\*/`)
	err = fs.WalkDir(os.DirFS("css"), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".css") {
			return nil
		}
		data, err := fs.ReadFile(os.DirFS("css"), path)
		if err != nil {
			return err
		}
		src := cssCommentRe.ReplaceAllString(string(data), "")
		if m := cssSelectorRe.FindString(src); m != "" {
			t.Errorf("%s: CSS contains a .hidden class selector: %s", path, m)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk css: %v", err)
	}
}

// TestNoInlineComments guards the source-style rule (AGENTS.md): in the
// JS sources, comments never share a line with code — every comment gets
// its own line. Heuristic: flags lines where a comment marker (// or /*)
// directly follows a statement terminator (; { } )), the shape every
// inline comment had. Lines with // inside string or regex literals
// (e.g. settings.js's regex) do not match — the marker there is not
// preceded by a terminator.
func TestNoInlineComments(t *testing.T) {
	inlineRe := regexp.MustCompile(`[;{})]\s*(//|/\*)`)
	err := fs.WalkDir(os.DirFS("js"), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".js") {
			return nil
		}
		data, err := fs.ReadFile(os.DirFS("js"), path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(data), "\n") {
			if inlineRe.MatchString(line) {
				t.Errorf("%s:%d: comment shares a line with code: %q", path, i+1, strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk js: %v", err)
	}
}

// TestNoBlockComments guards the source-style rule (AGENTS.md): JS sources
// use // line comments plus /** */ JSDoc doc blocks (stripped by
// bundle_js.go's stripJSDoc before minifying) — never a plain /* */
// block comment. The check flags every "/*" that is not a "/**" opener.
func TestNoBlockComments(t *testing.T) {
	err := fs.WalkDir(os.DirFS("js"), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".js") {
			return nil
		}
		data, err := fs.ReadFile(os.DirFS("js"), path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(data), "\n") {
			for j := 0; j+1 < len(line); j++ {
				if line[j] == '/' && line[j+1] == '*' && (j+2 >= len(line) || line[j+2] != '*') {
					t.Errorf("%s:%d: non-JSDoc block comment in JS source — use // line comments or /** */ JSDoc: %q", path, i+1, strings.TrimSpace(line))
					break
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk js: %v", err)
	}
}

// TestMinifiedJSHasNoBlockComments guards bundle_js.go's stripJSDoc: the
// minified bundles under static/js must not contain any block comment —
// /** */ JSDoc is stripped before minifying and plain /* */ is forbidden in
// sources (TestNoBlockComments), so a "/*" left in a .min.js means the
// stripper missed one (e.g. a comment marker inside a string or regex
// literal confusing the scanner).
func TestMinifiedJSHasNoBlockComments(t *testing.T) {
	err := fs.WalkDir(embeddedFS, "static/js", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".js") {
			return nil
		}
		data, err := embeddedFS.ReadFile(path)
		if err != nil {
			return err
		}
		if i := strings.Index(string(data), "/*"); i >= 0 {
			t.Errorf("%s: block comment survives minification (stripJSDoc in bundle_js.go) at byte %d", path, i)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk static/js: %v", err)
	}
}

// TestThemeListGapRuleInBundle guards the compound-selector fix for the
// system page's vertical gap: .settings-theme-list's margin-bottom must
// beat .settings-radio-list's later margin: 0 shorthand (equal specificity
// would let the shorthand win and collapse the gap before the "Language"
// heading to 0).
func TestThemeListGapRuleInBundle(t *testing.T) {
	bundle := readStatic(t, "css/settings.min.css") // css/settings.css is bundled into it
	if !strings.Contains(bundle, ".settings-radio-list.settings-theme-list{margin-bottom:1rem}") {
		t.Error("CSS bundle lacks .settings-radio-list.settings-theme-list{margin-bottom:1rem} — the theme list's bottom gap loses the cascade to .settings-radio-list's margin: 0")
	}
}

// TestPrettyRadiosRuleInBundle guards the settings radio/checkbox block
// from css/settings.css — a port of the old app's global app.css rules
// (gray-400 border, no unchecked fill, blue-600 checked with the old
// app's SVG dot), scoped by the .settings parent class with a
// :not(.settings-hidden) exclusion so the clip-hidden inputs (mode
// controls, particle thumbnails, dashboard toggles) stay hidden, plus
// the user-requested vertical-align: middle, plus the flex-centered
// label lines (.settings-radio, .settings-bg-effect-label) that center
// radios on the full line box for cap-height text.
func TestPrettyRadiosRuleInBundle(t *testing.T) {
	bundle := readStatic(t, "css/settings.min.css") // css/settings.css is bundled into it
	base := `.settings input[type="radio"]:not(.settings-hidden){height:1rem;width:1rem;cursor:pointer;border:1px solid var(--color-gray-400)`
	if !strings.Contains(bundle, base) {
		t.Error("CSS bundle lacks the .settings-parent radio base rule (1rem, gray-400 border, no fill)")
	}
	if !strings.Contains(bundle, `input[type="radio"]:not(.settings-hidden):checked{background-image:url("data:image/svg+xml,%3csvg`) ||
		!strings.Contains(bundle, `border-color:var(--color-blue-600);background-color:var(--color-blue-600)`) {
		t.Error("CSS bundle lacks the old-app checked-radio rule (SVG dot, blue-600 border+fill)")
	}
	if !strings.Contains(bundle, `border-radius:50%;vertical-align:middle}`) {
		t.Error("CSS bundle lacks vertical-align:middle on radios (user request: center with texts)")
	}
	// Label lines are flex rows: align-items:center centers the radio on
	// the full line box (cap-height aware) — vertical-align:middle alone
	// centers on the x-height and reads low next to capitalized text.
	if !strings.Contains(bundle, `.settings-bg-effect-label{display:flex;align-items:center}`) {
		t.Error("CSS bundle lacks flex centering on the effects label line (radio/text vertical mismatch)")
	}
	if !strings.Contains(bundle, `.settings-radio{display:flex;align-items:center;gap:0.25rem`) {
		t.Error("CSS bundle lacks flex centering on .settings-radio label lines")
	}
	if !strings.Contains(bundle, `.settings input[type="checkbox"]:not(.settings-hidden){height:1rem;width:1rem`) {
		t.Error("CSS bundle lacks the .settings-parent checkbox rule (dot-matrix checkbox)")
	}
	if !strings.Contains(bundle, `.settings-hidden{position:absolute;width:1px;height:1px`) {
		t.Error("CSS bundle lacks the shared .settings-hidden clip rule")
	}
	if !strings.Contains(bundle, `.settings-bg-form select{background-image:url("data:image/svg+xml;charset=utf-8,`) {
		t.Error("CSS bundle lacks the old-app select chevron rule")
	}
	if strings.Contains(bundle, ":is(.settings-radio") {
		t.Error("CSS bundle still uses the :is() container list — controls must be scoped by the .settings parent class")
	}
	// A broad rule without the :not() exclusion would override the 1px
	// clip size of hidden inputs and un-hide them.
	if strings.Contains(bundle, `.settings input[type="radio"]{`) {
		t.Error("CSS bundle contains a .settings radio rule without the :not(.settings-hidden) exclusion — would un-hide clipped inputs")
	}
}

// TestBgRandomAvailabilityRulesInBundle guards the random provider gating
// in the CSS bundle: the disabled mode-label style must exist (random
// mode stays visible but not selectable when no provider is available)
// and the skipped reddit integration must leave no CSS behind.
func TestBgRandomAvailabilityRulesInBundle(t *testing.T) {
	bundle := readStatic(t, "css/settings.min.css") // css/settings.css is bundled into it
	if !strings.Contains(bundle, `.settings-bg-modelabel-disabled{opacity:0.45;cursor:not-allowed}`) {
		t.Error("CSS bundle lacks the disabled mode-label rule (random mode without providers)")
	}
	if strings.Contains(bundle, "bg-provider-reddit") || strings.Contains(bundle, "subredditsrow") {
		t.Error("CSS bundle still contains reddit integration rules")
	}
}

// TestControlsUserSelectRuleInBundle guards the global user-select rules
// for controls (AGENTS.md): none on buttons, [role="button"] and labels,
// with text selection re-enabled inside the form fields those labels
// wrap (user-select is inherited).
func TestControlsUserSelectRuleInBundle(t *testing.T) {
	bundle := readStatic(t, "css/common.min.css") // css/base.css is bundled into it
	if !strings.Contains(bundle, `button,[role="button"],label{-webkit-user-select:none;user-select:none}`) {
		t.Error("CSS bundle lacks the global user-select:none rule for buttons, [role=button] and labels")
	}
	if !strings.Contains(bundle, `label input,label select,label textarea{-webkit-user-select:text;user-select:text}`) {
		t.Error("CSS bundle lacks the user-select:text re-enable for form fields inside labels")
	}
}

func TestCSSBundlesServed(t *testing.T) {
	h := StaticHandler(testBuildDate)
	for _, name := range cssBundleNames {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/"+name, nil))

		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want %d", name, rec.Code, http.StatusOK)
			continue
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
			t.Errorf("%s: Content-Type = %q, want text/css", name, ct)
		}
		if etag := rec.Header().Get("ETag"); etag == "" {
			t.Errorf("%s: no ETag header (fixed filenames validate via ETag)", name)
		}
		if lm := rec.Header().Get("Last-Modified"); lm == "" {
			t.Errorf("%s: no Last-Modified header (build date %q parses)", name, testBuildDate)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != staticCacheControl {
			t.Errorf("%s: Cache-Control = %q, want staticCacheControl (revalidate via validators)", name, cc)
		}
		if rec.Body.String() != readStatic(t, name) {
			t.Errorf("%s: served body differs from the embedded bundle", name)
		}
	}
}

// TestStaticAssetConditionalRequests guards the validator mechanism
// (AGENTS.md: all static assets validate via ETag/Last-Modified): a
// conditional request with matching validators must answer 304 Not
// Modified with an empty body; stale validators must answer 200 with the
// full body. Covers a CSS bundle, a JS file and a nested image.
func TestStaticAssetConditionalRequests(t *testing.T) {
	h := StaticHandler(testBuildDate)
	buildTime, err := time.Parse(time.RFC3339, testBuildDate)
	if err != nil {
		t.Fatalf("testBuildDate does not parse: %v", err)
	}
	older := buildTime.Add(-time.Hour).UTC().Format(http.TimeFormat)

	for _, name := range []string{"css/common.min.css", "js/widgets.min.js", "img/particles/stars.png"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/"+name, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200", name, rec.Code)
			continue
		}
		etag := rec.Header().Get("ETag")
		lastMod := rec.Header().Get("Last-Modified")
		if etag == "" || lastMod == "" {
			t.Errorf("%s: validators missing: ETag=%q Last-Modified=%q", name, etag, lastMod)
			continue
		}
		if cc := rec.Header().Get("Cache-Control"); cc != staticCacheControl {
			t.Errorf("%s: Cache-Control = %q, want staticCacheControl (revalidate via validators)", name, cc)
		}

		get := func(headers map[string]string) *httptest.ResponseRecorder {
			req := httptest.NewRequest(http.MethodGet, "/static/"+name, nil)
			for k, v := range headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			return rec
		}

		if rec := get(map[string]string{"If-None-Match": etag}); rec.Code != http.StatusNotModified {
			t.Errorf("%s: If-None-Match with current ETag: status = %d, want 304", name, rec.Code)
		} else if rec.Body.Len() != 0 {
			t.Errorf("%s: 304 response must have an empty body", name)
		}

		if rec := get(map[string]string{"If-None-Match": `"stale"`}); rec.Code != http.StatusOK {
			t.Errorf("%s: If-None-Match with stale ETag: status = %d, want 200", name, rec.Code)
		} else if rec.Body.String() != readStatic(t, name) {
			t.Errorf("%s: stale-ETag response body differs from the embedded file", name)
		}

		if rec := get(map[string]string{"If-Modified-Since": lastMod}); rec.Code != http.StatusNotModified {
			t.Errorf("%s: If-Modified-Since at build date: status = %d, want 304", name, rec.Code)
		}
		if rec := get(map[string]string{"If-Modified-Since": older}); rec.Code != http.StatusOK {
			t.Errorf("%s: If-Modified-Since before build date: status = %d, want 200", name, rec.Code)
		}
	}
}

// TestNoInlineScripts guards the CSP no-inline-script rule (AGENTS.md):
// templates must only reference external files under /static. Also
// verifies the page's script files are referenced.
func TestNoInlineScripts(t *testing.T) {
	data := DashboardData{
		User:          &user.Info{Lang: "en"},
		Settings:      &userconfig.UserConfig{},
		IsDashboard:   true,
		localizedData: newLocalizedData(i18n.Load(), "en"),
	}

	var buf strings.Builder
	if err := templates.ExecuteTemplate(&buf, "dashboard", data); err != nil {
		t.Fatalf("render dashboard: %v", err)
	}
	html := buf.String()

	if n := strings.Count(html, "<script>"); n != 0 {
		t.Errorf("found %d inline script blocks — script-src 'self' blocks them; use external files under /static", n)
	}
	for _, src := range []string{`src="static/js/theme.min.js"`, `src="static/js/widgets.min.js"`, `src="static/js/prefetch.min.js"`, `src="static/js/dashboard.min.js"`} {
		if !strings.Contains(html, src) {
			t.Errorf("rendered page missing %s", src)
		}
	}
}

func TestStaticJSServed(t *testing.T) {
	h := StaticHandler(testBuildDate)
	for _, path := range []string{"/static/js/theme.min.js", "/static/js/widgets.min.js", "/static/js/prefetch.min.js", "/static/js/dashboard.min.js", "/static/js/clock.min.js", "/static/js/stopwatch.min.js", "/static/js/timer.min.js", "/static/js/weather.min.js", "/static/js/calendar.min.js", "/static/js/settings-weather.min.js", "/static/js/bg-triangles.min.js", "/static/js/bg-static.min.js", "/static/js/bg-random.min.js", "/static/js/bg-particles.min.js"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200", path, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
			t.Errorf("%s: Content-Type = %q, want text/javascript", path, ct)
		}
		if rec.Header().Get("ETag") == "" {
			t.Errorf("%s: no ETag header", path)
		}
		if rec.Header().Get("Last-Modified") == "" {
			t.Errorf("%s: no Last-Modified header (build date %q parses)", path, testBuildDate)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != staticCacheControl {
			t.Errorf("%s: Cache-Control = %q, want staticCacheControl", path, cc)
		}
	}
}

// TestStaticImageServed guards validator + Content-Type handling for
// nested binary assets (AGENTS.md: all of /static/ gets validators).
func TestStaticImageServed(t *testing.T) {
	h := StaticHandler(testBuildDate)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/img/particles/stars.png", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "image/png") {
		t.Errorf("Content-Type = %q, want image/png", ct)
	}
	if rec.Header().Get("ETag") == "" || rec.Header().Get("Last-Modified") == "" {
		t.Error("image response lacks ETag/Last-Modified validators")
	}
	if rec.Body.String() != readStatic(t, "img/particles/stars.png") {
		t.Error("served body differs from the embedded file")
	}
}

// TestNoInlineStyleAttributes guards the CSP no-inline-style rule
// (AGENTS.md): templates carry show/hide state in the [hidden] attribute.
// Admin-configured message HTML is emitted verbatim and may contain style
// attributes — those are the admin's responsibility, so this guard renders
// pages without messages.
func TestNoInlineStyleAttributes(t *testing.T) {
	translator := i18n.Load()
	loc := newLocalizedData(translator, "en")

	// Dashboard with a filter-only engine — exercises the conditional
	// hidden attribute on the submit button.
	dash := searchbarTestData([]*sysconfig.SearchEngine{
		{Title: "Filter", FilterDashboard: true},
	})
	pages := map[string]string{"dashboard": renderDashboard(t, dash)}

	for _, page := range []string{"clock", "stopwatch", "timer"} {
		data := ClockData{
			User:             &user.Info{Lang: "en"},
			Settings:         &userconfig.UserConfig{},
			ActiveTab:        page,
			ShowClock:        true,
			ShowSettingsText: true,
			localizedData:    loc,
		}
		var buf strings.Builder
		if err := templates.ExecuteTemplate(&buf, page, data); err != nil {
			t.Fatalf("render %s: %v", page, err)
		}
		pages[page] = buf.String()
	}

	wdata := WeatherPageData{
		User:     &user.Info{Lang: "en"},
		Settings: &userconfig.UserConfig{},
		Current:  &weather.CurrentWeather{},
		Rows: []ForecastRow{
			{Idx: 0, Timestamp: testTSNoon, Text: "clear", Temp: 5, FeelsLike: 3},
		},
		Charts: []ChartData{
			buildChart("Temperature", []float64{5, 6}, "", nil, "°", []int64{testTSNoon, testTSSameDay}),
		},
		localizedData: loc,
	}
	var wbuf strings.Builder
	if err := templates.ExecuteTemplate(&wbuf, "weather", wdata); err != nil {
		t.Fatalf("render weather: %v", err)
	}
	pages["weather"] = wbuf.String()

	for name, html := range pages {
		if strings.Contains(html, `style="`) {
			t.Errorf("%s: rendered HTML contains an inline style attribute — blocked by CSP style-src 'self'", name)
		}
	}
}

// TestPageShellIncludesHeaderAndWidgets guards the page-shell invariant
// (templates/layout.html): every full page renders exactly one page header
// before its <main> and loads widgets.js exactly once after it — both come
// from page-body-open/page-foot, never from the page templates themselves.
func TestPageShellIncludesHeaderAndWidgets(t *testing.T) {
	translator := i18n.Load()
	loc := newLocalizedData(translator, "en")

	render := func(name string, data any) string {
		t.Helper()
		var buf strings.Builder
		if err := templates.ExecuteTemplate(&buf, name, data); err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
		return buf.String()
	}
	clockData := func(page string) ClockData {
		return ClockData{
			User:             &user.Info{Lang: "en"},
			Settings:         &userconfig.UserConfig{},
			ActiveTab:        page,
			ShowClock:        true,
			ShowSettingsText: true,
			localizedData:    loc,
		}
	}
	weatherData := WeatherPageData{
		User:     &user.Info{Lang: "en"},
		Settings: &userconfig.UserConfig{},
		Current:  &weather.CurrentWeather{},
		Rows: []ForecastRow{
			{Idx: 0, Timestamp: testTSNoon, Text: "clear", Temp: 5, FeelsLike: 3},
		},
		Charts: []ChartData{
			buildChart("Temperature", []float64{5, 6}, "", nil, "°", []int64{testTSNoon, testTSSameDay}),
		},
		localizedData: loc,
	}
	settingsData := func(page string) SettingsData {
		d := settingsTestData()
		d.ActiveTab = page
		return d
	}
	weatherSettings := settingsData("weather")
	weatherSettings.WeatherProviderConfigured = true
	weatherSettings.WeatherMode = "zip"
	weatherSettings.WeatherUnits = "metric"

	pages := map[string]string{
		"dashboard":           renderDashboard(t, searchbarTestData(nil)),
		"clock":               render("clock", clockData("clock")),
		"stopwatch":           render("stopwatch", clockData("stopwatch")),
		"timer":               render("timer", clockData("timer")),
		"weather":             render("weather", weatherData),
		"settings-system":     renderSettingsPage(t, "settings-system", settingsData("system")),
		"settings-weather":    renderSettingsPage(t, "settings-weather", weatherSettings),
		"settings-admin":      renderSettingsPage(t, "settings-admin", settingsData("admin")),
		"settings-dashboard":  renderSettingsPage(t, "settings-dashboard", settingsData("dashboard")),
		"settings-about":      renderSettingsPage(t, "settings-about", settingsData("about")),
		"settings-background": renderSettingsPage(t, "settings-background", settingsData("background")),
	}

	for name, html := range pages {
		if n := strings.Count(html, `<header class="header">`); n != 1 {
			t.Errorf("%s: header count = %d, want exactly 1", name, n)
		}
		if n := strings.Count(html, "static/js/widgets.min.js"); n != 1 {
			t.Errorf("%s: widgets.js count = %d, want exactly 1", name, n)
		}
		if n := strings.Count(html, "static/js/prefetch.min.js"); n != 1 {
			t.Errorf("%s: prefetch.js count = %d, want exactly 1", name, n)
		}
		hi := strings.Index(html, `<header class="header">`)
		mi := strings.Index(html, "<main")
		wi := strings.Index(html, "static/js/widgets.min.js")
		if hi == -1 || mi == -1 || hi > mi {
			t.Errorf("%s: page header must render before <main>", name)
		}
		if wi == -1 || mi == -1 || wi < mi {
			t.Errorf("%s: widgets.js must load after <main>", name)
		}
	}
}

// TestUserIDHeaderTraversalEndToEnd proves the full chain for the
// userconfig path-traversal fix: a crafted Remote-User header value flows
// through user.Middleware into userconfig.Set unmodified, and the config
// file must still land inside usersDir/config under its encoded name —
// never at the traversed location outside usersDir.
func TestUserIDHeaderTraversalEndToEnd(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	envCfg := &envconfig.Config{HTTPHeaderUserID: "Remote-User"}

	var setErr error
	handler := user.Middleware(envCfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := user.FromContext(r.Context())
		if u == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		cfg := *userCfgSrv.Get(u.UserID)
		cfg.Theme = "dark"
		setErr = userCfgSrv.Set(u.UserID, &cfg)
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Remote-User", "../../etc/pwned")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	if setErr != nil {
		t.Fatalf("Set failed: %v", setErr)
	}

	// The config was written under the encoded name inside usersDir/config.
	encoded := filepath.Join(dir, "config", "..%2F..%2Fetc%2Fpwned.json")
	if _, err := os.Stat(encoded); err != nil {
		t.Errorf("encoded config file not written inside usersDir: %v", err)
	}
	// Nothing at the traversed location outside usersDir.
	traversed := filepath.Join(filepath.Dir(dir), "etc", "pwned.json")
	if _, err := os.Stat(traversed); !os.IsNotExist(err) {
		t.Errorf("traversal write escaped usersDir: %q exists (err=%v)", traversed, err)
	}
}

// TestPageShellBackgroundEffects guards the shell rendering of the
// background effects as fixed divs with CSS classes whose values live in
// css/background.css (AGENTS.md: old-app inline style= values are
// CSP-forbidden).
func TestPageShellBackgroundEffects(t *testing.T) {
	render := func(bg *userconfig.BackgroundConfig) string {
		data := searchbarTestData(nil)
		if bg != nil {
			data.Settings.Backgrounds = []userconfig.BackgroundConfig{*bg}
		}
		return renderDashboard(t, data)
	}

	html := render(&userconfig.BackgroundConfig{Blur: "dark", Dots: true})
	for _, want := range []string{`class="bg-effect bg-blur-dark"`, `class="bg-effect bg-dots"`} {
		if !strings.Contains(html, want) {
			t.Errorf("blur=dark+dots: %q missing from page shell", want)
		}
	}

	html = render(&userconfig.BackgroundConfig{Blur: "light"})
	if !strings.Contains(html, `class="bg-effect bg-blur-light"`) {
		t.Error("blur=light: bg-blur-light div missing")
	}
	if strings.Contains(html, "bg-dots") {
		t.Error("blur=light without dots: bg-dots must not render")
	}

	// No effects configured (false / unset / empty config): no overlay
	// divs, and rendering must not error on the empty Backgrounds slice.
	for name, bg := range map[string]*userconfig.BackgroundConfig{
		"blur=false":      {Blur: false},
		"blur=bogus":      {Blur: "bogus"},
		"empty config":    nil,
		"dots=false only": {Dots: false},
	} {
		html = render(bg)
		for _, unwanted := range []string{"bg-blur-dark", "bg-blur-light", "bg-dots"} {
			if strings.Contains(html, unwanted) {
				t.Errorf("%s: %q must not render", name, unwanted)
			}
		}
	}
}

// TestBackgroundEffectClassesInBundle guards that the effect values
// survived CSS bundling+minification (the dot matrix is a base64 data
// URL — the minifier must not corrupt it).
func TestBackgroundEffectClassesInBundle(t *testing.T) {
	bundle := readStatic(t, "css/common.min.css") // css/background.css is bundled into it
	for _, want := range []string{
		".bg-blur-dark{z-index:-70;background:linear-gradient(to right,rgba(5,8,101,0.8),rgba(0,24,49,0))}",
		".bg-blur-light{z-index:-70;background:linear-gradient(to right,rgba(245,235,235,0.6),rgba(255,24,49,0))}",
		".bg-dots{z-index:-60;opacity:0.2;background:url(\"data:image/svg+xml;base64,",
		".bg-triangles{z-index:-80;width:100%;height:100%}",
		".bg-particles{z-index:0;width:100%;height:100%}",
	} {
		if !strings.Contains(bundle, want) {
			t.Errorf("CSS bundle lacks %q", want)
		}
	}
}

// TestRenderStatusTemplateError covers renderStatus's failure path: an
// unknown template name must produce a 500, not a silent 200 with an
// empty body.
func TestRenderStatusTemplateError(t *testing.T) {
	rec := httptest.NewRecorder()
	renderStatus(rec, httptest.NewRequest(http.MethodGet, "/", nil), http.StatusOK, "no-such-template", nil)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "template error") {
		t.Errorf("body = %q, want template error message", rec.Body.String())
	}
}

// TestRenderHTMLCaching guards the HTML cache validators (user decision:
// link prefetching, js/prefetch.js): every HTML render carries a
// content-hash ETag + Cache-Control: private, no-cache, and a matching
// If-None-Match answers 304 without a body — for 200 renders only, error
// pages always render fully.
func TestRenderHTMLCaching(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	envCfg := &envconfig.Config{SingleUserMode: true}
	handler := user.Middleware(envCfg, SettingsRedirectHandler(userCfgSrv, i18n.Load()))

	get := func(ifNoneMatch string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/settings", nil)
		if ifNoneMatch != "" {
			req.Header.Set("If-None-Match", ifNoneMatch)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	rec := get("")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("HTML response lacks an ETag")
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "private, no-cache" {
		t.Errorf("Cache-Control = %q, want private, no-cache", cc)
	}

	// Matching validator — plain, weak (W/) form, list member and "*" —
	// answers 304 with no body.
	for _, inm := range []string{etag, "W/" + etag, `"deadbeefdeadbeef", ` + etag, "*"} {
		rec = get(inm)
		if rec.Code != http.StatusNotModified {
			t.Errorf("If-None-Match %q: status = %d, want 304", inm, rec.Code)
		}
		if rec.Body.Len() != 0 {
			t.Errorf("If-None-Match %q: 304 carried a body", inm)
		}
	}

	// Non-matching validator → full 200 with body.
	rec = get(`"deadbeefdeadbeef"`)
	if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Errorf("non-matching If-None-Match: status = %d, body = %d bytes", rec.Code, rec.Body.Len())
	}

	// Error pages render fully even with a matching validator.
	notFound := user.Middleware(envCfg, NotFoundHandler(userCfgSrv, weather.NewClient("", time.Minute, 100, time.Second, time.Second), i18n.Load()))
	req := httptest.NewRequest(http.MethodGet, "/foo", nil)
	rec = httptest.NewRecorder()
	notFound.ServeHTTP(rec, req)
	notFoundEtag := rec.Header().Get("ETag")
	if notFoundEtag == "" {
		t.Fatal("404 page lacks an ETag")
	}
	req = httptest.NewRequest(http.MethodGet, "/foo", nil)
	req.Header.Set("If-None-Match", notFoundEtag)
	rec = httptest.NewRecorder()
	notFound.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("404 with matching If-None-Match: status = %d, want 404 (no 304 for error pages)", rec.Code)
	}
}

// TestStaticHandlerNoDirectoryListing guards the no-directory-listing
// security fix (AGENTS.md): StaticHandler never delegates to FileServer —
// only files in the build-time ETag manifest are served, so every
// directory path form (trailing slash, canonical-redirect form,
// dot-segment cleaning to a directory) and every missing file answers
// 404 while real files keep working.
func TestStaticHandlerNoDirectoryListing(t *testing.T) {
	h := StaticHandler(testBuildDate)

	for _, path := range []string{
		"/static/",
		"/static/js/",
		"/static/js",             // FileServer would 301-redirect to js/ then list
		"/static/css/",           // real subdirectory
		"/static/js/..",          // cleans to the root directory
		"/static/js/../",         // cleans to the root directory
		"/static/nonexistent.js", // missing file — same 404 as a directory
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code == http.StatusOK {
			t.Errorf("GET %s: status = 200, want no listing (404)", path)
		}
		if strings.Contains(rec.Body.String(), "<a href=") {
			t.Errorf("GET %s: body contains a directory listing", path)
		}
	}

	for _, path := range []string{"/static/js/theme.min.js", "/static/js/widgets.min.js"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s: status = %d, want 200", path, rec.Code)
		}
	}
}

// TestPageShellTrianglesBackground guards the triangles background layer:
// in triangles mode the shell renders the canvas plus bg-triangles.js,
// which generates the pattern itself; every other mode renders neither.
// The nested settings page verifies the RelBase prefix inside the `with`
// block ($.RelBase).
func TestPageShellTrianglesBackground(t *testing.T) {
	triangleScripts := []string{
		`class="bg-effect bg-triangles"`,
		`static/js/bg-triangles.min.js`,
	}

	// Dashboard (flat page, RelBase ""): triangles mode renders both.
	data := searchbarTestData(nil)
	data.Settings.Backgrounds = []userconfig.BackgroundConfig{{Background: "triangles"}}
	html := renderDashboard(t, data)
	for _, want := range triangleScripts {
		if !strings.Contains(html, want) {
			t.Errorf("triangles mode: %q missing from dashboard shell", want)
		}
	}
	if !strings.Contains(html, `src="static/js/bg-triangles.min.js"`) {
		t.Error("dashboard: bg-triangles.min.js src must be unprefixed (RelBase \"\")")
	}

	// Nested settings page (RelBase "../"): the script carries the prefix.
	sdata := settingsTestData()
	sdata.Settings.Backgrounds = []userconfig.BackgroundConfig{{Background: "triangles"}}
	html = renderSettings(t, sdata)
	for _, want := range []string{`src="../static/js/bg-triangles.min.js"`} {
		if !strings.Contains(html, want) {
			t.Errorf("nested page: %q missing (RelBase prefix inside with-block)", want)
		}
	}

	for name, bg := range map[string]*userconfig.BackgroundConfig{
		"static":         {Background: "static"},
		"random":         {Background: "random"},
		"empty mode":     {Background: ""},
		"nil background": nil,
	} {
		data := searchbarTestData(nil)
		if bg != nil {
			data.Settings.Backgrounds = []userconfig.BackgroundConfig{*bg}
		}
		html := renderDashboard(t, data)
		for _, unwanted := range triangleScripts {
			if strings.Contains(html, unwanted) {
				t.Errorf("%s: %q must not render", name, unwanted)
			}
		}
	}
}

// TestPageShellParticlesBackground guards the particles layer of the
// bg-layers define (templates/layout.html): when the background config's
// Particles field names one of the nine effects, the shell renders the
// bg-particles canvas with data-particles=<name> and loads
// bg-particles.min.js with the page-depth RelBase prefix, after the dots
// layer; false, unknown names and a missing background config render
// nothing. Old app: ParticlesBackground in src/routes/+layout.svelte.
func TestPageShellParticlesBackground(t *testing.T) {
	data := searchbarTestData(nil)
	data.Settings.Backgrounds = []userconfig.BackgroundConfig{{Particles: "snow", Dots: true}}
	html := renderDashboard(t, data)
	for _, want := range []string{
		`class="bg-effect bg-particles"`,
		`data-particles="snow"`,
		`src="static/js/bg-particles.min.js"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("particles=snow: %q missing from dashboard shell", want)
		}
	}
	if strings.Index(html, "bg-dots") > strings.Index(html, "bg-particles") {
		t.Error("particles canvas must render after the dots layer in the shell")
	}

	// Every known particle name validates and renders its data attribute.
	for _, name := range bgParticleList[1:] {
		data := searchbarTestData(nil)
		data.Settings.Backgrounds = []userconfig.BackgroundConfig{{Particles: name}}
		html := renderDashboard(t, data)
		if !strings.Contains(html, `data-particles="`+name+`"`) {
			t.Errorf("particles=%s: data-particles attribute missing", name)
		}
	}

	// Nested settings page (RelBase "../"): the script src carries the prefix.
	sdata := settingsTestData()
	sdata.Settings.Backgrounds = []userconfig.BackgroundConfig{{Particles: "leaves"}}
	html = renderSettingsPage(t, "settings-background", sdata)
	for _, want := range []string{`data-particles="leaves"`, `src="../static/js/bg-particles.min.js"`} {
		if !strings.Contains(html, want) {
			t.Errorf("nested page: %q missing (RelBase prefix inside with-block)", want)
		}
	}

	// Not selected / invalid / absent: no particles layer at all.
	for name, particles := range map[string]any{
		"false":        false,
		"bogus":        "bogus",
		"empty string": "",
	} {
		data := searchbarTestData(nil)
		data.Settings.Backgrounds = []userconfig.BackgroundConfig{{Particles: particles}}
		if html := renderDashboard(t, data); strings.Contains(html, "bg-particles") {
			t.Errorf("%s: bg-particles must not render", name)
		}
	}
	data = searchbarTestData(nil)
	if html := renderDashboard(t, data); strings.Contains(html, "bg-particles") {
		t.Error("nil background: bg-particles must not render")
	}
}

// TestDashboardHeaderSettingsLink guards the dashboard header's settings
// link (AGENTS.md): the static href points directly at the first tab
// (works without JS and pre-JS); widgets.js rewrites it client-side, so
// the HTML carries no tab data.
func TestDashboardHeaderSettingsLink(t *testing.T) {
	data := searchbarTestData(nil)
	html := renderDashboard(t, data)

	if !strings.Contains(html, `href="settings/background" id="header-settings-link"`) {
		t.Error("dashboard: settings link must point directly at the first tab (no interstitial)")
	}
	if strings.Contains(html, "data-settings-tabs") {
		t.Error("dashboard: HTML must not render data-settings-tabs (list is hardcoded in widgets.js)")
	}
}

// TestSettingsTabsJSListMatches guards the hardcoded tab lists in
// js/widgets.js and js/settings-redirect.js against settingsTabs drift.
func TestSettingsTabsJSListMatches(t *testing.T) {
	keys := make([]string, len(settingsTabs))
	for i, tab := range settingsTabs {
		keys[i] = tab.Key
	}
	want := "['" + strings.Join(keys, "', '") + "']"
	for _, src := range []string{"js/widgets.js", "js/settings-redirect.js"} {
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatalf("read %s: %v", src, err)
		}
		if !strings.Contains(string(data), want) {
			t.Errorf("%s: hardcoded tab list missing or out of sync with settingsTabs (want %s)", src, want)
		}
	}
}

// TestHandlersNoUser guards the shared fail-fast branch: every handler
// refuses requests without a user in the context (middleware not installed).
func TestHandlersNoUser(t *testing.T) {
	dir := t.TempDir()
	userCfgSrv, err := userconfig.NewServer(dir)
	if err != nil {
		t.Fatalf("userconfig server: %v", err)
	}
	sysCfg, err := sysconfig.LoadDefault()
	if err != nil {
		t.Fatalf("sysconfig default: %v", err)
	}
	sysSrv := sysconfig.NewServer(sysCfg)
	weatherClient := weather.NewClient("", time.Minute, 100, time.Second, time.Second)
	calendarClient := calendar.NewClient(time.Minute, 100, time.Second, time.Second)
	translator := i18n.Load()
	envCfg := &envconfig.Config{}
	searchCache := httpcache.New(time.Minute, 100)

	handlers := map[string]http.HandlerFunc{
		"BackgroundImageHandler":  BackgroundImageHandler(userCfgSrv, envCfg),
		"BackgroundRandomHandler": BackgroundRandomHandler(userCfgSrv, envCfg),
		"ClockHandler":            ClockHandler(userCfgSrv, weatherClient, translator, "clock"),
		"DashboardHandler":        DashboardHandler(userCfgSrv, sysSrv, weatherClient, calendarClient, translator),
		"CalendarPageHandler":     CalendarPageHandler(userCfgSrv, sysSrv, weatherClient, calendarClient, translator),
		"CalendarWidgetHandler":   CalendarWidgetHandler(userCfgSrv, sysSrv, calendarClient, translator),
		"NotFoundHandler":         NotFoundHandler(userCfgSrv, weatherClient, translator),
		"SettingsHandler":         SettingsHandler(userCfgSrv, weatherClient, translator, "test", "test", envCfg),
		"SettingsRedirectHandler": SettingsRedirectHandler(userCfgSrv, translator),
		"SettingsSaveHandler":     SettingsSaveHandler(userCfgSrv, sysSrv, weatherClient, calendarClient, searchCache, translator, envCfg),
		"WeatherPageHandler":      WeatherPageHandler(userCfgSrv, weatherClient, translator),
		"WeatherWidgetHandler":    WeatherWidgetHandler(weatherClient, userCfgSrv, translator),
	}
	for name, h := range handlers {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("%s: status = %d, want 500", name, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "user middleware not installed") {
			t.Errorf("%s: body missing middleware error: %s", name, rec.Body.String())
		}
	}
}
