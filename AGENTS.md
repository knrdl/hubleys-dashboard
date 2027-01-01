# AGENTS.md — hubleys-go

Go port of the SvelteKit dashboard at `../hubleys-dashboard`. Read the old app's
source before implementing anything — features behave **exactly** like the old
app unless the user decides otherwise. `TODO.md` tracks open work; this file
holds standing constraints and traps. Items marked **(user decision)** are settled
— do not revisit or "fix" them.

## Constraints

- stdlib only (`golang.org/x/sys`, `gopkg.in/yaml.v3`); no frameworks, Tailwind
  or JS libraries — nothing vendored under `static/lib/` (the triangles
  background is hand-written in `js/bg-triangles.js`; it sets only the canvas
  bitmap size, never `canvas.style`, so the `.bg-triangles` class keeps stretching
  it on resize).
- Fail-fast on invalid config. Build-time asset bundling; no generated artifacts
  committed to git.
- **Relative links only** — the app must work under a subpath.
- CSS-only view transitions (`@view-transition` in `css/base.css`).
- One JS file per page: sources `internal/ui/js/` → minified `static/js/*.min.js`;
  templates in per-feature folders under `internal/ui/templates/`; localStorage
  keys `hubleys:<area>:<name>`.
- JS comments: full-line `//` only, never inline after code; `/** */` JSDoc
  blocks are allowed and stripped by bundle_js.go (stripJSDoc) before
  minifying, plain `/* */` never (minifier rules; guarded by
  TestNoInlineComments / TestNoBlockComments / TestMinifiedJSHasNoBlockComments);
  prefer `const`/`let`. The minifier joins lines with one space — keep
  semicolons everywhere; ASI safety is verified by inspection only (no JS
  runtime here).
- **Page shell** (`templates/layout.html`): every full page composes `head-open` +
  its own `<title>{{.T "key"}}</title>` + `head-close` + `page-body-open` + content
  define + `page-foot`. The shell itself renders the header, `theme.min.js`
  (before first paint) and the page-foot scripts (`widgets.min.js`,
  `prefetch.min.js`). Page templates add only their content define, title line,
  page-CSS `<link>` and page script. Fragments never use the shell. Exception
  (user decision): the `/settings` interstitial composes
  `head-open`/`head-close`/`bg-layers`/`html-foot` directly.
- Routing: `/` catch-all renders the 404 page with the standard shell (RelBase
  from path depth, `relBaseFor`); handlers with user-controlled segments (e.g.
  `/settings/{page}`) delegate unknown values to shared `renderNotFound`.
- Semantic HTML (`<main>`, `<nav>`, `<header>`, `<time>`, `<button>`).
- `user-select: none` on all controls (global rule in `css/base.css`; re-enabled
  for `label input/select/textarea`) — do not remove or scope down.
- Show/hide state uses the `[hidden]` attribute only (`el.hidden = cond`; SVG
  elements use setAttribute/removeAttribute); `[hidden]{display:none!important}`
  in `css/base.css` wins over classes.
- Never build filesystem paths from raw request-header values: userids arrive
  via `Remote-User` and go through `userconfig.escapeUserID`; any new
  header-derived path needs the same encoding or a containment check.
- CSRF is folded into `securityheaders.Middleware`: unsafe methods need
  `Sec-Fetch-Site: same-origin`, else 403 (Origin/Referer deliberately not
  consulted — user decision). Proxies must not strip the header.

## Build & test

```sh
cd internal/ui && go generate ./...   # bundle_css.go → bundle_js.go → gen_static_etags.go
cd .. && go build ./... && go vet ./... && go test ./... -race -count=1
```

- **After changing ANY file under `static/`, re-run `go generate`** (the etag
  manifest init panics on mismatch; TestStaticEtagsMatchContent guards).
- Generated outputs (`static/css/*.min.css`, `static/js/*.min.js`,
  `static_etags_gen.go`) are git-ignored; sources live outside `static/` so
  `//go:embed templates static` embeds only generated files. Templates and static
  are embedded — a rebuild is required to see changes.
- CSS: sources `internal/ui/css/` → fixed-name `.min.css` groups in
  `static/css/` (`groups` in bundle_css.go; cascade order = listing order;
  `common.min.css` is linked by head-close on every page; each clock bundle =
  `clock-shared.css` + its page source, so clock pages link one stylesheet).
- Static caching (user decision): StaticHandler serves only manifest files (never
  delegates to http.FileServer — everything else 404s) with build-time ETag +
  Last-Modified + `Cache-Control: max-age=0, stale-while-revalidate=86400`
  (`staticCacheControl` const). The same SWR policy covers runtime disk files at
  stable URLs: admin favicon at `/favicon` (FAVICON_FILE if present, else the
  embedded default), wallpapers, logos. Uploaded backgrounds are immutable (fresh
  random ID per upload) → `max-age=31536000, immutable` (`uploadCacheControl`).
- HTML responses (user decision, for link prefetching): content-hash ETag +
  `Cache-Control: private, no-cache` on every render; 304 only for 200 renders.
  js/prefetch.js injects `<link rel="prefetch">` for hovered same-origin links
  (100 ms hover intent, immediate on mousedown/touchstart, dedup via the injected
  elements) plus the target page's css/js bundle (name = last path segment).
- SLOC counter: `go run ./cmd/sloc` from the repo root.

## CSP (internal/securityheaders) — hard constraint, do not weaken

Policy: `default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self'
data: https: http:; connect-src 'self'; object-src 'none'; base-uri 'self';
frame-ancestors 'self'; form-action 'self' https: http:` — sent on all
`text/html` responses, plus `X-Frame-Options: SAMEORIGIN` on every response.
`form-action` deliberately allows http:/https: for the external search engines
(user decision). **No `prefetch-src` directive** (unsupported by major browsers;
prefetching falls back to `default-src 'self'`).

- No inline `<script>` (all JS is external under `/static/js/`); no inline
  `style="..."` attributes — carry state in `[hidden]` or CSSOM `el.style.x`.
- Small per-element data travels as `data-*` attributes; derive repeatable values
  client-side via the URL API — no JSON script blobs.
- Never echo upstream error chains to clients (they embed API keys / full
  request URLs): generic client message, details via slog (no-leak tests).
- Admin-configured `messages[].html` is emitted verbatim (trusted admin content);
  browsers block its `style=` — the admin's responsibility, do not "fix".
- When adding UI, check the rendered HTML for `style=` / inline scripts.

## Authz (internal/authz, internal/sysconfig, internal/ui/dashboard.go)

- Defaults resolve at **parse time** (`sysconfig.Parse` → `sanitize()`);
  request-time code is a **pure rule filter** (`authz.IsUserAllowed`) on copies —
  never re-derive defaults in handlers, never mutate the shared sysconfig.
  `AccessRule` is a value type; zero value = fail-closed. **Trap:** never run a
  hand-built config through `sanitize()` — its unset rules would be overwritten
  by defaults; it has exactly one call site (inside `Parse`).

## Settings & background (internal/ui/settings.go, background*.go, templates/)

- Settings tabs register in `settingsTabs` plus a `settings-<key>` template define
  in their own file under `templates/settings/`; startup panics if a tab lacks one.
  The nav is the only per-user tab list: `visibleSettingsTabs(u)` hides `admin`
  from non-admins (old app: `{#if data.isAdmin}` in settings/+layout.svelte).
  No tab data in HTML anywhere — widgets.js and settings-redirect.js validate
  the stored last tab against a hardcoded list in the JS (sync with `settingsTabs`;
  TestSettingsTabsJSListMatches guards). The save handler 403s non-admins regardless.
- `/settings` interstitial redirects to the last opened tab (localStorage key
  written by settings.js, validated against the hardcoded list in
  settings-redirect.js, fallback first tab `background`, `noscript` fallback);
  the header settings link skips it (user decision): static `settings/background`
  href + `id="header-settings-link"`, rewritten by widgets.js. Nested pages
  need `shell.RelBase = "../"` (widgets.js reads `data-rel-base`); run
  TestSettingsLinksResolve when touching shared templates.
- Template data split: `localizedData` (pure i18n: translator, lang, `T`,
  `TileCtx`) vs `shellData` (RelBase, ShowWeatherNotConfigured, BgURL) — do not
  move shell state into `localizedData`. The tab list lives on `SettingsData.Tabs`
  only, never on `shellData`.
- Saves: form POST to the same subpath, server updates its fields
  (**copy-then-Set**, never mutate the cached config), 303 with a *relative*
  Location. Weather location fields are filled-or-empty (user decision).
  `LanguageMiddleware` wires after `user.Middleware`. `search.Handler` fetches
  autocomplete results uncached (user decision — it takes no
  `*httpcache.Cache`; the admin reload clears only the weather and calendar
  caches). Header weather tri-state (old-app
  parity, `weatherHeaderState`): no key → nothing; key but no location →
  wrench link to settings/weather; configured → widget.
- `/background/{slug}` and `/background/wallpaper/{wallpaper...}` serve files
  with no config gate (user request); authentication comes from user.Middleware
  in the wiring, not the handlers.
- Background layers render in the bg-layers define of layout.html: constant
  effects (blur dark/light, dot matrix) as CSS classes from `css/background.css`
  (inline `style=` is CSP-forbidden); exactly one layer script per mode (user
  decision) — `bg-triangles.js` (generates the pattern itself; seed persisted in
  localStorage `hubleys:background:triangles-seed`, 1 h TTL), `bg-static.js`
  (applies server-rendered `data-bg-url` via CSSOM), `bg-random.js` (localStorage
  pick `hubleys:background:random-image` with `expiresAt: -1` = never, applied
  stale-while-revalidate, refreshed via `GET /background` JSON `{url,
  expiresAt}` on load when expired/missing and on window focus; the endpoint sends
  `Cache-Control: no-store` and generic errors only; unsplash-returned URLs are
  validated server-side — absolute https URLs with a host only). Random mode
  deviates from the old app's bgimg cookie (user decision): the client picks, the
  server never calls providers during render.
- z-index layering: base gradient -100 < image -90 < triangles -80 < blur -70 <
  dots -60 < non-positioned content < particles 0 < positioned/clickable content
  (dashboard tiles are `position: relative` like the old app's Tile.svelte,
  widgets z-10) < header 50. The particles canvas (`z-index: 0`,
  `pointer-events: auto`) attaches its listeners to itself (old-app
  `detectsOn: "canvas"`), so ONLY direct clicks on the canvas register — clicks on
  tiles/links/widgets land on the elements above it. `js/bg-particles.js` is a
  hand-written vanilla canvas engine mimicking tsparticles v3.9.1 with the old
  app's nine definitions (v2-only option keys ignored, as v3 ignores them); all
  user deviations from the old JSONs are marked inline in that file. The shell
  renders `<canvas class="bg-effect bg-particles" data-particles="NAME">` +
  bg-particles.min.js when `BackgroundConfig.ParticlesName` returns a name; the
  settings radio list is ui.go's `bgParticleList` built from
  `userconfig.ParticlesNames`.

## Translations — no hardcoded user-facing strings

- All user-facing text goes through i18n: `internal/i18n/locales/{en,de,es,uk,ar}/*.json`,
  flattened dot keys (`"common.close"`). Usage: `{{.T "domain.key"}}` in templates,
  `translator.T(lang, key)` in Go. Fallback: requested locale → English → the key.
- **Every key must exist in all 5 locale files with identical key sets**
  (TestTranslationsComplete) — including titles, placeholders, aria-labels,
  `title=` attributes.
- Accept-Language reduces tags to the base subtag (`de-DE` → `de`, user decision).
- Client-side ICU formatting uses `document.documentElement.lang` — pass
  `undefined` (not a hardcoded fallback) when lang is empty.

## Tests — write them for everything

- New handlers, helpers, template output and behavior all get tests
  (`-race -count=1`). Template tests execute the template with test data and assert
  on HTML substrings; `ui_test.go` holds the cross-cutting template/CSS/CSP
  invariant guards. Invariant guards must be **mutation-verified**: temporarily
  break the thing, watch the test fail, revert, watch it pass.
- JS is not unit-tested (no node in this environment) — keep it simple and verify
  via rendered HTML + manual smoke tests. Go's cover tool does NOT measure
  template branches — only compiled Go statements.

## Porting from the old app

- Old app root: `../hubleys-dashboard`. TODO.md lists the old-app sources for each
  remaining item — consult them before implementing.
- Tailwind classes → plain CSS in `internal/ui/css/<feature>.css`, with comments
  mapping back to the original classes (see existing files for the style).
- Icons: Font Awesome 7 solid SVGs as `{{define "icon-<name>"}}` blocks in
  `templates/icons.html` (class `icon`, `aria-hidden="true"`,
  `fill="currentColor"`); usage `{{icon "name"}}`. CC BY 4.0 — attribution link
  required on the about tab; keep it when touching icons or the about page.
- Known intentional deviations are noted above and in TODO.md — check before
  "fixing" something that looks like a bug.
- Dashboard widgets with upstream feeds (weather, calendar) share one pattern:
  the handler tries a failfast server-side query and embeds the rendered widget,
  otherwise renders a `*-loading` placeholder and the page JS fetches the
  rendered fragment (`/weather/widget.html`, `/calendar/widget.html`, 204 =
  hidden) and swaps it via `outerHTML`. The old app's `/calendar/entries` JSON
  endpoint is deliberately not ported — the widget refreshes via the rendered
  fragment (user decision).

## Housekeeping

- `TODO.md` tracks remaining work — remove entries when they are implemented.
- Minimal diffs; match existing style. All Go code is gofmt-clean — keep
  `gofmt -l .` empty.
