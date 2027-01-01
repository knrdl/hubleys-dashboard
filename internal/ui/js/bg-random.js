/**
 * @file Random background (mode "random"): pick from GET /background,
 * stored in localStorage, applied via CSSOM; stale-while-revalidate —
 * refreshed when expired/missing and on window focus. A fresh pick is
 * preloaded and swapped in only once it has loaded, so the previous
 * image stays on screen while the new one downloads.
 */
(function() {
    'use strict';

    const STORE_KEY = 'hubleys:background:random-image';
    const el = document.querySelector('.bg-image');
    if (!el) {
        return;
    }
    const relBase = document.documentElement.dataset.relBase || '';

    let current = null;

    /**
     * Root-absolute local URLs get the relBase prefix (subpath
     * deployments); external URLs pass through.
     * @param {string} url - server-returned URL
     * @returns {string} resolved URL
     */
    function localize(url) {
        if (url.charAt(0) === '/') {
            return relBase + url.substring(1);
        }
        return url;
    }

    /**
     * CSS-escapes a URL for the quoted url("...") value: a raw " would
     * terminate the CSS string early, and a raw \ is the CSS escape
     * character (a trailing \ would escape the closing quote). The
     * replace turns each " into \" and each \ into \\: the pattern
     * matches both characters, and the replacement is a backslash plus
     * $& (replace-speak for the matched character).
     * @param {string} url - URL to escape
     * @returns {string} escaped URL
     */
    function cssEscape(url) {
        return url.replace(/["\\]/g, '\\$&');
    }

    function applyURL(url) {
        el.style.backgroundImage = 'url("' + cssEscape(localize(url)) + '")';
    }

    /**
     * @returns {Object|null} the stored {url, expiresAt} entry (expiresAt
     * defaults to -1), or null when missing/malformed/unreadable
     */
    function readStore() {
        try {
            const raw = window.localStorage.getItem(STORE_KEY);
            if (!raw) {
                return null;
            }
            const entry = JSON.parse(raw);
            if (!entry || typeof entry.url !== 'string' || !entry.url) {
                return null;
            }
            if (typeof entry.expiresAt !== 'number') {
                entry.expiresAt = -1;
            }
            return entry;
        } catch (e) {
            console.error('could not read stored background image:', e);
            return null;
        }
    }

    function writeStore(entry) {
        try {
            window.localStorage.setItem(STORE_KEY, JSON.stringify(entry));
        } catch (e) {
            console.error('could not store background image:', e);
        }
    }

    function clearStore() {
        try {
            window.localStorage.removeItem(STORE_KEY);
        } catch (e) {
            console.error('could not clear stored background image:', e);
        }
    }

    function updateDownload(url) {
        const link = document.getElementById('bg-download');
        if (!link) {
            return;
        }
        link.href = localize(url);
        link.hidden = false;
    }

    /**
     * The -1 expiresAt sentinel means "never change", tested FIRST — a
     * naive timestamp compare would read it as long-expired. A missing
     * entry counts as expired (retry after a failed initial fetch).
     * @param {Object|null} entry - stored entry or null
     * @returns {boolean} true when expired/missing
     */
    function isExpired(entry) {
        return !entry || (entry.expiresAt !== -1 && Math.floor(Date.now() / 1000) >= entry.expiresAt);
    }

    /**
     * Fetches a fresh pick (cache: no-store) and validates it.
     * @returns {Promise<Object|null>} the {url, expiresAt} entry, or
     * null when the response carries no usable URL
     */
    function fetchPick() {
        return fetch(relBase + 'background', { cache: 'no-store' })
            .then(function(res) {
                if (!res.ok) {
                    throw new Error('fetch failed');
                }
                return res.json();
            })
            .then(function(data) {
                if (!data || typeof data.url !== 'string' || !data.url) {
                    return null;
                }
                return {
                    url: data.url,
                    expiresAt: typeof data.expiresAt === 'number' ? data.expiresAt : -1
                };
            });
    }

    /**
     * Preloads the pick's image and swaps it in only once it has fully
     * loaded: the old image stays on screen while the new one downloads,
     * and the CSSOM apply then paints from the memory cache (localize()
     * yields the same URL the swap requests) — no flash of the base
     * gradient. On load error the stored image is kept
     * (stale-while-revalidate).
     * @param {Object} entry - validated {url, expiresAt} pick
     */
    function applyWhenLoaded(entry) {
        const img = new Image();
        img.onload = function() {
            current = entry;
            writeStore(entry);
            applyURL(entry.url);
            updateDownload(entry.url);
        };
        img.onerror = function() {
            console.error('could not load background image');
            // keep the stored image (stale-while-revalidate grace)
        };
        img.src = localize(entry.url);
    }

    /**
     * Fetches a fresh pick and applies it once loaded; on any error keeps
     * the stored image (stale-while-revalidate).
     */
    function refresh() {
        fetchPick()
            .then(function(entry) {
                if (entry) {
                    applyWhenLoaded(entry);
                }
            })
            .catch(function(e) {
                console.error('could not refresh background image:', e);
                // keep the stored image (stale-while-revalidate grace)
            });
    }

    function maybeRefresh() {
        if (isExpired(current)) {
            refresh();
        }
    }

    current = readStore();
    if (current) {
        // applied immediately, even when expired (stale-while-revalidate)
        applyURL(current.url);
    }
    maybeRefresh();

    window.addEventListener('focus', maybeRefresh);

    function shuffle() {
        clearStore();
        refresh();
    }

    /**
     * Wires the shuffle button and the download link; on DOMContentLoaded
     * because this script loads before the form.
     */
    function wireButtons() {
        const shuffleBtn = document.getElementById('bg-shuffle');
        if (shuffleBtn) {
            shuffleBtn.addEventListener('click', shuffle);
            shuffleBtn.hidden = false;
        }
        if (current) {
            updateDownload(current.url);
        }
    }
    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', wireButtons);
    } else {
        wireButtons();
    }
})();
