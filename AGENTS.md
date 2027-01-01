# AGENTS.md — hubleys-go

Go port of the SvelteKit app at `../hubleys-dashboard.old`. Read the old app's source
before implementing — behavior matches it exactly unless marked **(user decision)**
(settled; do not revisit). `TODO.md` tracks open work; this file holds standing
constraints and traps.

## Constraints

- stdlib only (`golang.org/x/sys`, `gopkg.in/yaml.v3`); nothing vendored under
  `static/lib/`. Fail-fast on invalid config; build-time asset bundling; no generated
  artifacts committed; **relative links only** (must work under a subpath).
- One JS file per page: `internal/ui/js/` → `static/js/*.min.js`; templates in
  per-feature folders under `internal/ui/templates/`; localStorage keys
  `hubleys:<area>:<name>`. JS comments: full-line `//` only, `/** */` JSDoc allowed
  (stripped by bundle_js.go), plain `/* */` never (TestNoInlineComments /
  TestNoBlockComments / TestMinifiedJSHasNoBlockComments). Minifier joins lines with
  one space — semicolons everywhere; ASI safety by inspection only (no JS runtime).
- **Page shell** (`templates/layout.html`): full pages compose `head-open` +
  `<title>{{.T "key"}}</title>` + `head-close` + `page-body-open` + content define +
  `page-foot`; the shell renders header, `theme.min.js` (pre-paint) and page-foot
  scripts (`widgets.min.js`, `prefetch.min.js`). Fragments never use the shell.
  Exception (user decision): `/settings` composes
  `head-open`/`head-close`/`bg-layers`/`html-foot` directly.
- Routing: `/` catch-all renders 404 with the standard shell (RelBase from path
  depth, `relBaseFor`); user-controlled segments (e.g. `/settings/{page}`) delegate
  unknowns to shared `renderNotFound`.
- Semantic HTML (`<main>`, `<nav>`, `<header>`, `<time>`, `<button>`). Show/hide via
  `[hidden]` only (`el.hidden = cond`; SVG via set/removeAttribute) —
  `[hidden]{display:none!important}` beats classes. `user-select: none` on all
  controls (global rule, re-enabled for `label input/select/textarea`) — do not
  remove or scope down.
- Never build filesystem paths from raw request headers: `Remote-User` goes through
  `userconfig.escapeUserID`; new header-derived paths need the same encoding or a
  containment check.
- CSRF lives in `securityheaders.Middleware`: unsafe methods need
  `Sec-Fetch-Site: same-origin` else 403 (Origin/Referer deliberately not consulted
  — user decision). Proxies must not strip the header.

## Build & test

```sh
cd internal/ui && go generate ./...   # bundle_css.go → bundle_js.go → gen_static_etags.go
cd .. && go build ./... && go vet ./... && go test ./... -race -count=1
```

- After changing ANY file under `static/`, re-run `go generate` (etag manifest init
  panics on mismatch; TestStaticEtagsMatchContent). Generated outputs
  (`static/css/*.min.css`, `static/js/*.min.js`, `static_etags_gen.go`) are
  git-ignored; templates/static are embedded — rebuild to see changes.
- CSS: `internal/ui/css/` → fixed-name `.min.css` groups in `static/css/` (`groups`
  in bundle_css.go; cascade = listing order; `common.min.css` on every page; each
  clock page links one bundle = `clock-shared.css` + page source).
- Caching (user decision): StaticHandler serves only manifest files (else 404, never
  http.FileServer) with build-time ETag + Last-Modified +
  `max-age=0, stale-while-revalidate=86400` (`staticCacheControl`); same SWR for
  runtime disk files at stable URLs (admin `/favicon`, wallpapers, logos). Uploads
  are immutable → `max-age=31536000, immutable` (`uploadCacheControl`). HTML:
  content-hash ETag + `private, no-cache`, 304 only for 200s; prefetch.js prefetches
  hovered same-origin links plus the target page's css/js bundle. SLOC:
  `go run ./cmd/sloc`.

## CSP — hard constraint, do not weaken

`default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: https: http:; connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'self'; form-action 'self' https: http:`
on all `text/html`, plus `X-Frame-Options: SAMEORIGIN` everywhere. `form-action`
allows http/https for external search engines (user decision); no `prefetch-src`
(unsupported; falls back to `default-src 'self'`). SVGs get
`securityheaders.CSP_SVG` = `default-src 'none'; script-src 'none'; style-src 'unsafe-inline'`
(user decision — never serve SVG without it; ignored in `<img>`).

- No inline `<script>` or `style="..."`; state via `[hidden]` or CSSOM `el.style.x`.
  Small per-element data as `data-*` (derive repeatables client-side via the URL
  API) — no JSON script blobs.
- Client error responses are always generic static messages — never error-chain
  details (URLs, paths, template names): details go to slog (no-leak tests).
  URLs may appear in logs at **debug level only** (user decision); the admin
  reload failure therefore logs at Debug — sysconfig errors can embed configured
  calendar URLs with credentials (sysconfig/parse.go wraps them with `cal.URL`).
  Admin `messages[].html` is verbatim trusted content — do not "fix".
- When adding UI, check rendered HTML for `style=` / inline scripts.

## Authz

Defaults resolve at parse time (`sysconfig.Parse` → `sanitize()`); request-time code
is a pure rule filter (`authz.IsUserAllowed`) on copies — never re-derive defaults,
never mutate shared sysconfig. `AccessRule` zero value = fail-closed. **Trap:**
`sanitize()` has exactly one call site (inside `Parse`) — never run a hand-built
config through it.

## Settings & background

- Tabs register in `settingsTabs` + a `settings-<key>` template define under
  `templates/settings/` (startup panics if missing). `visibleSettingsTabs(u)` hides
  `admin` from non-admins; admin page is also GET-gated (user decision: non-admins
  get 403). No tab data in HTML — widgets.js / settings-redirect.js validate the
  stored tab against a hardcoded JS list (sync with `settingsTabs`;
  TestSettingsTabsJSListMatches).
- `/settings` interstitial redirects to the last opened tab (fallback `background`,
  noscript fallback); the header link skips it (user decision): static
  `settings/background` href + `id="header-settings-link"`, rewritten by widgets.js.
  Nested pages need `shell.RelBase = "../"`; run TestSettingsLinksResolve when
  touching shared templates.
- Template data split: `localizedData` (pure i18n) vs `shellData` (RelBase,
  ShowWeatherNotConfigured, BgURL) — never move shell state into `localizedData`;
  tab list on `SettingsData.Tabs` only.
- Saves: POST to same subpath, **copy-then-Set** (never mutate cached config), 303
  with relative Location. Weather location fields filled-or-empty (user decision).
  `LanguageMiddleware` after `user.Middleware`. search.Handler is uncached (user
  decision); calendar cache key = configured URL incl. userinfo (user decision —
  credentials in memory keys only, never logs), so `httpclient.FetchCached` takes an
  explicit cache key. Header weather tri-state (`weatherHeaderState`): no key →
  nothing; key, no location → wrench link; configured → widget.
- `/background/{slug}` and `/background/wallpaper/{wallpaper...}` serve files with no
  config gate (user request); auth comes from user.Middleware in the wiring.
- Background layers (bg-layers define): constant effects as CSS classes from
  `css/background.css` (inline `style=` is CSP-forbidden); exactly one layer script
  per mode (user decision): `bg-triangles.js` (seed in localStorage
  `hubleys:background:triangles-seed`, 1 h TTL), `bg-static.js` (`data-bg-url` via
  CSSOM), `bg-random.js` (localStorage pick `hubleys:background:random-image`,
  refreshed via `GET /background` JSON `{url, expiresAt}`, `no-store`, generic errors
  only, unsplash URLs validated server-side; client picks — server never calls
  providers during render, user decision vs old app's bgimg cookie).
- z-index: gradient -100 < image -90 < triangles -80 < blur -70 < dots -60 <
  particles 0 < positioned content (tiles `position: relative`, widgets z-10) <
  header 50. The particles canvas (`z-index: 0`, listeners on itself) registers ONLY
  direct canvas clicks — clicks on tiles/widgets land on elements above.
  `js/bg-particles.js` mimics tsparticles v3.9.1 with the old app's nine definitions
  (deviations marked inline); shell renders `<canvas class="bg-effect bg-particles"
  data-particles="NAME">` + bg-particles.min.js when
  `BackgroundConfig.ParticlesName` is set; radio list = `bgParticleList` from
  `userconfig.ParticlesNames`.

## Translations — no hardcoded user-facing strings

All user-facing text via i18n: `internal/i18n/locales/{en,de,es,uk,ar}/*.json`,
flattened dot keys; `{{.T "domain.key"}}` in templates, `translator.T(lang, key)` in
Go. Fallback: requested → English → key. **Every key in all 5 locale files with
identical key sets** (TestTranslationsComplete) — titles, placeholders, aria-labels,
`title=`. Accept-Language reduces to base subtag (`de-DE` → `de`, user decision).
Client ICU uses `document.documentElement.lang` — pass `undefined` when empty.

## Tests — write them for everything

Test all new handlers, helpers, template output, behavior (`-race -count=1`).
Template tests execute with test data and assert HTML substrings; `ui_test.go` holds
cross-cutting template/CSS/CSP invariant guards — **mutation-verified** (break it,
watch it fail, revert, watch it pass). JS is not unit-tested (no node) — verify via
rendered HTML + smoke tests. Go cover does not measure template branches.

## Porting from the old app

- Old app root: `../hubleys-dashboard`; TODO.md lists old-app sources per item.
- Tailwind → plain CSS in `internal/ui/css/<feature>.css` with comments mapping back
  to the original classes.
- Icons: Font Awesome 7 solid SVGs as `{{define "icon-<name>"}}` in
  `templates/icons.html`; use `{{icon "name"}}`. CC BY 4.0 — keep the attribution
  link on the about tab.
- Intentional deviations are noted above / in TODO.md — check before "fixing" what
  looks like a bug.
- Upstream-feed widgets (weather, calendar): handler tries a failfast server-side
  query and embeds the widget, else renders a `*-loading` placeholder; page JS
  fetches `/weather/widget.html` / `/calendar/widget.html` (204 = hidden) and swaps
  via `outerHTML`. `/calendar/entries` JSON deliberately not ported (user decision).
- RRULE (`internal/calendar/parser.go`): `INTERVAL` capped at `maxRRuleInterval`
  (overflow fix), parser panics recovered per-feed, ≤ `maxEntriesPerFeed` (1000)
  entries/feed (user decision, DoS hardening); corpus + rfc5545 tests guard it.
- Hostile-feed hardening: bodies capped at `maxResponseBytes` (16 MiB,
  `httpclient.cappedReader`) and ICS nesting at `maxComponentDepth` (64) — both fail
  the feed with a generic error (no-leak) → calendar error banner.

## Housekeeping

- `TODO.md` tracks remaining work — remove entries when implemented.
- Minimal diffs; match existing style; keep `gofmt -l .` empty.
