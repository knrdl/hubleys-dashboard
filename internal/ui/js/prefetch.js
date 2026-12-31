/**
 * @file Link prefetching (user decision): hover/press on a same-origin
 * link injects <link rel="prefetch"> for its HTML plus the target page's
 * css/js bundles. HTML responses are revalidated on navigation (ETag +
 * private, no-cache), static bundles are stale-while-revalidate — a
 * prefetched copy is never served stale per-user. Best-effort: failures
 * are ignored. External/download/non-http(s)/current-page links are
 * skipped. Dedup: the injected elements are the record.
 */
(function() {
    let hoverTimer = null;

    /**
     * The target page's bundle URLs: static/{css,js}/<name>.min.* under
     * the deployment root, name = last path segment ("dashboard" for the
     * root, "settings" for all settings tabs — the settings extras are
     * deliberately not prefetched). Shell assets load on every page and
     * are never prefetched.
     * @param {URL} url - the resolved link URL
     * @returns {string[]} the css and js bundle URLs
     */
    function pageAssets(url) {
        const path = url.pathname;
        let name;
        if (path.endsWith('/')) {
            name = 'dashboard';
        } else if (path.endsWith('/settings') || path.includes('/settings/')) {
            name = 'settings';
        } else {
            name = path.slice(path.lastIndexOf('/') + 1);
        }
        const root = name === 'dashboard' ? path : path.slice(0, path.lastIndexOf('/' + name)) + '/';
        const base = url.origin + root + 'static/';
        return [base + 'css/' + name + '.min.css', base + 'js/' + name + '.min.js'];
    }

    function linkFromEvent(event) {
        const target = event.target;
        if (!target || !target.closest) {
            return null;
        }
        return target.closest('a[href]');
    }

    /**
     * Appends <link rel="prefetch"> unless already present (the injected
     * elements are the dedup record).
     * @param {string} href - absolute URL
     */
    function injectPrefetch(href) {
        const links = document.head.querySelectorAll('link[rel="prefetch"]');
        for (const link of links) {
            if (link.href === href) {
                return;
            }
        }
        const link = document.createElement('link');
        link.rel = 'prefetch';
        link.href = href;
        document.head.appendChild(link);
    }

    /**
     * Prefetches the link target and its page bundles; skips downloads,
     * cross-origin, non-http(s) and the current page.
     * @param {HTMLAnchorElement} a - the link
     */
    function prefetchLink(a) {
        if (a.hasAttribute('download')) {
            return;
        }
        let url;
        try {
            url = new URL(a.getAttribute('href'), document.baseURI);
        } catch (e) {
            console.error('could not parse link href for prefetch:', e);
            return;
        }
        if (url.origin !== location.origin) {
            return;
        }
        if (url.protocol !== 'http:' && url.protocol !== 'https:') {
            return;
        }
        if (url.pathname === location.pathname && url.search === location.search) {
            return;
        }
        url.hash = '';
        injectPrefetch(url.href);
        for (const asset of pageAssets(url)) {
            injectPrefetch(asset);
        }
    }

    function onPress(event) {
        const a = linkFromEvent(event);
        if (a) {
            prefetchLink(a);
        }
    }

    // Hover intent: prefetch only after the pointer rested on a link for
    // a moment, so sweeping the mouse across the page causes no fetches.
    document.addEventListener('mouseover', function(event) {
        if (hoverTimer !== null) {
            clearTimeout(hoverTimer);
        }
        const a = linkFromEvent(event);
        hoverTimer = a ? setTimeout(function() {
            prefetchLink(a);
        }, 100) : null;
    });

    document.addEventListener('mouseout', function() {
        if (hoverTimer !== null) {
            clearTimeout(hoverTimer);
            hoverTimer = null;
        }
    });

    // Press intent: prefetch immediately on mouse/touch down.
    document.addEventListener('mousedown', onPress);
    document.addEventListener('touchstart', onPress, { passive: true });
})();
