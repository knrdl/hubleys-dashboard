/**
 * @file Random background (mode "random"): pick from GET /background,
 * stored in localStorage, applied via CSSOM; stale-while-revalidate —
 * refreshed when expired/missing and on window focus.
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

    function applyURL(url) {
        // CSS-escape the URL for the quoted url("...") value: a raw "
        // would terminate the CSS string early, and a raw \ is the CSS
        // escape character (a trailing \ would escape the closing
        // quote). The replace turns each " into \" and each \ into \\:
        // the pattern matches both characters, and the replacement is
        // a backslash plus $& (replace-speak for the matched character).
        el.style.backgroundImage = 'url("' + localize(url).replace(/["\\]/g, '\\$&') + '")';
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
     * Fetches a fresh pick (cache: no-store), stores and applies it; on
     * error keeps the stored image (stale-while-revalidate).
     */
    function refresh() {
        fetch(relBase + 'background', { cache: 'no-store' })
            .then(function(res) {
                if (!res.ok) {
                    throw new Error('fetch failed');
                }
                return res.json();
            })
            .then(function(data) {
                if (!data || typeof data.url !== 'string' || !data.url) {
                    return;
                }
                const entry = {
                    url: data.url,
                    expiresAt: typeof data.expiresAt === 'number' ? data.expiresAt : -1
                };
                current = entry;
                writeStore(entry);
                applyURL(entry.url);
                updateDownload(entry.url);
            })
            .catch(function(e) {
                console.error('could not refresh background image:', e);
                // keep the stored image (stale-while-revalidate grace)
            });
    }

    current = readStore();
    if (current) {
        // applied immediately, even when expired (stale-while-revalidate)
        applyURL(current.url);
    }
    if (isExpired(current)) {
        refresh();
    }

    window.addEventListener('focus', function() {
        if (isExpired(current)) {
            refresh();
        }
    });

    /**
     * Wires the shuffle button (clear + refresh) and the download link;
     * on DOMContentLoaded because this script loads before the form.
     */
    function wireButtons() {
        const shuffleBtn = document.getElementById('bg-shuffle');
        if (shuffleBtn) {
            shuffleBtn.addEventListener('click', function() {
                clearStore();
                refresh();
            });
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
