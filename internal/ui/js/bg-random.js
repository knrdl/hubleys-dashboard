/**
 * @file Random background (mode "random"): pick from GET /background,
 * stored in localStorage, applied via CSSOM; stale-while-revalidate —
 * refreshed when expired/missing and on window focus. A pick is preloaded
 * and applied only once it has loaded, so the previous image stays on
 * screen while the new one downloads. An apply that took some time to
 * load fades the layer in (opacity transition on .bg-image,
 * css/background.css); a cached, near-instant load is shown immediately.
 * Each new request supersedes the previous one: the in-flight pick fetch
 * is aborted (AbortController) and the in-flight image preload is
 * cancelled, so superseded downloads never apply.
 */
(function() {
    'use strict';

    const STORE_KEY = 'hubleys:background:random-image';
    // loads faster than this (memory/disk cache hits) are shown without
    // a fade — the fade would only add perceived lag
    const FADE_MIN_LOAD_MS = 100;
    const el = document.querySelector('.bg-image');
    if (!el) {
        return;
    }
    const relBase = document.documentElement.dataset.relBase || '';

    let current = null;
    // in-flight pick fetch (aborted when a new refresh starts) and
    // in-flight image preload (cancelled when a new preload starts)
    let pickController = null;
    let preloadImg = null;
    let preloadToken = 0;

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

    /**
     * @param {string} url - server-returned URL
     */
    function applyURL(url) {
        el.style.backgroundImage = 'url("' + cssEscape(localize(url)) + '")';
    }

    /**
     * Applies the image with a fade-in: opacity drops to 0 with the
     * transition disabled (a previous image snaps out instead of fading
     * away slowly), the new background paints, a forced reflow commits
     * opacity 0 as the transition's starting value, and opacity returns
     * to 1 — the CSS transition on .bg-image then fades the layer in over
     * the base gradient. Callers must have preloaded the image
     * (applyWhenLoaded) so it paints from the memory cache during the fade.
     * @param {string} url - server-returned URL
     */
    function applyURLFaded(url) {
        el.style.transition = 'none';
        el.style.opacity = '0';
        applyURL(url);
        void el.offsetWidth;
        el.style.transition = '';
        el.style.opacity = '1';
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
     * @param {AbortSignal} signal - aborts the request when superseded
     * @returns {Promise<Object|null>} the {url, expiresAt} entry, or
     * null when the response carries no usable URL
     */
    function fetchPick(signal) {
        return fetch(relBase + 'background', { cache: 'no-store', signal: signal })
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
     * yields the same URL the swap requests). A load that took at least
     * FADE_MIN_LOAD_MS fades in (applyURLFaded); a cached, near-instant
     * load is shown immediately (applyURL). A new preload cancels the
     * previous one (handlers detached, src cleared — which aborts the
     * download — and a token guard drops stale callbacks). On load error
     * the stored image is kept (stale-while-revalidate). The load event
     * does not fire for every image (a cached image can be complete
     * synchronously), so after setting src the complete state is checked
     * and settles directly — settle() runs exactly once.
     * @param {Object} entry - validated {url, expiresAt} pick
     */
    function applyWhenLoaded(entry) {
        if (preloadImg) {
            preloadImg.onload = null;
            preloadImg.onerror = null;
            preloadImg.src = '';
        }
        const token = ++preloadToken;
        const started = Date.now();
        const img = new Image();
        preloadImg = img;
        let settled = false;
        function settle(ok) {
            if (settled || token !== preloadToken) {
                // already settled, or superseded by a newer preload
                return;
            }
            settled = true;
            if (!ok) {
                console.error('could not load background image');
                // keep the stored image (stale-while-revalidate grace)
                return;
            }
            current = entry;
            writeStore(entry);
            if (Date.now() - started >= FADE_MIN_LOAD_MS) {
                applyURLFaded(entry.url);
            } else {
                applyURL(entry.url);
            }
            updateDownload(entry.url);
        }
        img.onload = function() {
            settle(true);
        };
        img.onerror = function() {
            settle(false);
        };
        img.src = localize(entry.url);
        // cached image: complete synchronously and some browsers then
        // never fire load — settle directly (naturalWidth 0 = broken)
        if (img.complete) {
            settle(img.naturalWidth > 0);
        }
    }

    /**
     * Fetches a fresh pick and applies it once loaded; aborts any
     * in-flight pick fetch first (a new request supersedes it). On any
     * non-abort error keeps the stored image (stale-while-revalidate).
     */
    function refresh() {
        if (pickController) {
            pickController.abort();
        }
        pickController = new AbortController();
        const signal = pickController.signal;
        fetchPick(signal)
            .then(function(entry) {
                if (entry) {
                    applyWhenLoaded(entry);
                }
            })
            .catch(function(e) {
                if (signal.aborted) {
                    // superseded by a newer request
                    return;
                }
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
        // applied once loaded, even when expired (stale-while-revalidate)
        applyWhenLoaded(current);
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
