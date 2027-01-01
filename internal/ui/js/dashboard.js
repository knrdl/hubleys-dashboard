/**
 * @file Dashboard page: search bar, dashboard tile filtering, and message
 * dismissal. The form is server-rendered with the first engine so it
 * works without JS; this file takes over from there.
 */
(function() {
    'use strict';

    // --- messages ---
    // Runs before the searchbar early-return below: messages also work
    // on dashboards without a search bar.
    Array.prototype.forEach.call(document.querySelectorAll('.messages-section .message'), function(article) {
        const btn = article.querySelector('.message-close');
        if (!btn) return;
        btn.addEventListener('click', function() {
            // Pin the current height, force a reflow, then transition to
            // the .message-closing state (height/padding/margin to 0).
            article.style.height = article.offsetHeight + 'px';
            void article.offsetHeight;
            article.classList.add('message-closing');
            setTimeout(function() {
                article.hidden = true;
            }, 400);
        });
    });

    // --- menu tile popups ---
    // <dialog> + showModal(): top layer, ::backdrop overlay, native Escape
    // (cancel event) and focus trapping. Runs before the searchbar
    // early-return below: popups also work on dashboards without a search
    // bar.

    /**
     * Opens the popup centered on the click point, clamped to the
     * viewport with a 10px pad.
     */
    function openPopup(dialog, x, y) {
        if (dialog._closeTimer) {
            clearTimeout(dialog._closeTimer);
            dialog._closeTimer = null;
        }
        dialog.classList.remove('tile-popup-closing');
        if (dialog.open) return;
        dialog.showModal();
        const pad = 10;
        const w = dialog.offsetWidth;
        const h = dialog.offsetHeight;
        const px = window.innerWidth - w > pad ? pad : 0;
        const py = window.innerHeight - h > pad ? pad : 0;
        dialog.style.left = Math.max(px, Math.min(x - Math.floor(w / 2), window.innerWidth - w - px)) + 'px';
        dialog.style.top = Math.max(py, Math.min(y - Math.floor(h / 2), window.innerHeight - h - py)) + 'px';
    }

    /**
     * Closes after the 200ms scale-out transition.
     */
    function closePopup(dialog) {
        if (!dialog.open || dialog._closeTimer) return;
        dialog.classList.add('tile-popup-closing');
        dialog._closeTimer = setTimeout(function() {
            dialog._closeTimer = null;
            dialog.close();
            dialog.classList.remove('tile-popup-closing');
        }, 200);
    }

    /**
     * Wires tile popups: .tile-menu/.tile-menu-more open the tile's dialog
     * at the click point (stopPropagation keeps parent popups open); any
     * click reaching the dialog, or Escape (native cancel), closes it.
     */
    function initMenuPopups() {
        // Triggers: the menu tile button, or the ellipsis button on tiles
        // with both a URL and a menu. stopPropagation keeps a parent popup
        // open when a nested menu tile is clicked.
        Array.prototype.forEach.call(document.querySelectorAll('.tile-menu, .tile-menu-more'), function(btn) {
            btn.addEventListener('click', function(e) {
                e.stopPropagation();
                const wrap = btn.closest('.tile-wrap');
                const dialog = wrap ? wrap.querySelector(':scope > .tile-popup') : null;
                if (dialog) openPopup(dialog, e.clientX, e.clientY);
            });
        });
        // Any click reaching the dialog closes it — backdrop, padding,
        // links (navigation still happens). stopPropagation keeps ancestor
        // popups open when interacting with a nested popup. Escape goes
        // through the native cancel event so it animates like a click.
        Array.prototype.forEach.call(document.querySelectorAll('.tile-popup'), function(dialog) {
            dialog.addEventListener('click', function(e) {
                e.stopPropagation();
                closePopup(dialog);
            });
            dialog.addEventListener('cancel', function(e) {
                e.preventDefault();
                closePopup(dialog);
            });
        });
    }

    initMenuPopups();

    // --- split position scroll buttons ---
    // Rendered hidden; revealed here once wired (progressive enhancement —
    // without JS they stay hidden). Runs before the searchbar early-return
    // below: split also works on dashboards without a search bar.
    const dashboardMain = document.querySelector('main.dashboard');
    Array.prototype.forEach.call(document.querySelectorAll('.scroll-button'), function(btn) {
        btn.addEventListener('click', function() {
            if (!dashboardMain) return;
            dashboardMain.scrollTo({
                top: btn.getAttribute('data-scroll') === 'up' ? 0 : window.innerHeight,
                behavior: 'smooth'
            });
        });
        btn.hidden = false;
    });

    const form = document.getElementById('searchbar-form');
    if (!form) return;

    const group = document.getElementById('searchbar-group');
    const select = document.getElementById('searchbar-engine');
    const input = document.getElementById('searchbar-input');
    const hiddenInputs = document.getElementById('searchbar-hidden');
    const datalist = document.getElementById('searchboxAutocomplete');
    const submitBtn = document.getElementById('searchbar-submit');

    const STORE_KEY = 'hubleys:search:selected-engine';

    /**
     * Builds the engine descriptor from an option's dataset — or the
     * form's own dataset when there is no select (single engine).
     */
    function engineFromDataset(ds, searchURL) {
        return {
            search_url: searchURL,
            search_parameter: ds.searchParameter,
            autocomplete_url: ds.autocompleteUrl || '',
            filter_dashboard: ds.filterDashboard === 'true',
            target: ds.target
        };
    }

    const engines = [];
    if (select) {
        Array.prototype.forEach.call(select.options, function(opt) {
            engines.push(engineFromDataset(opt.dataset, opt.value));
        });
    } else {
        engines.push(engineFromDataset(form.dataset, form.dataset.searchUrl));
    }

    let selectedEngine = engines[0];
    let wheelBlocked = false;
    let debounceTimer = null;

    function findEngine(searchURL) {
        for (let i = 0; i < engines.length; i++) {
            if (engines[i].search_url === searchURL) return engines[i];
        }
        return null;
    }

    function applyEngine() {
        form.action = selectedEngine.search_url;
        form.target = selectedEngine.target;
        input.name = selectedEngine.search_parameter;

        // Hidden inputs are the search_url's query params, in order. The
        // filter_dashboard engine has no search_url — new URL('') would
        // throw (old app guards with {#if selectedEngine.search_url}).
        hiddenInputs.textContent = '';
        if (selectedEngine.search_url) {
            try {
                new URL(selectedEngine.search_url).searchParams.forEach(function(value, key) {
                    const h = document.createElement('input');
                    h.type = 'hidden';
                    h.name = key;
                    h.value = value;
                    hiddenInputs.appendChild(h);
                });
            } catch (e) {
                console.error('could not parse search url:', e);
            }
        }

        if (submitBtn) {
            submitBtn.hidden = !selectedEngine.search_url;
        }

        updateFilter();
    }

    function selectEngine(engine) {
        selectedEngine = engine;
        if (select) select.value = engine.search_url;
        try {
            localStorage.setItem(STORE_KEY, engine.search_url);
        } catch (e) {
            console.error('could not save selected search engine:', e);
        }
        applyEngine();
    }

    // --- engine selection ---

    try {
        selectedEngine = findEngine(localStorage.getItem(STORE_KEY)) || selectedEngine;
    } catch (e) {
        console.error('could not read selected search engine:', e);
    }
    if (select) select.value = selectedEngine.search_url;
    applyEngine();

    if (select) {
        select.addEventListener('change', function() {
            input.focus();
            selectEngine(findEngine(select.value) || selectedEngine);
        });
    }

    // Cycle engines with the wheel, blocked for 333ms after each switch.
    group.addEventListener('wheel', function(e) {
        e.preventDefault();
        if (wheelBlocked) return;
        wheelBlocked = true;
        setTimeout(function() { wheelBlocked = false; }, 333);
        const idx = engines.indexOf(selectedEngine);
        if (e.deltaY > 0 && idx < engines.length - 1) selectEngine(engines[idx + 1]);
        else if (e.deltaY < 0 && idx > 0) selectEngine(engines[idx - 1]);
    });

    // --- autocomplete ---

    function setAutocomplete(results) {
        datalist.textContent = '';
        results.forEach(function(r) {
            const o = document.createElement('option');
            o.value = r;
            datalist.appendChild(o);
        });
    }

    /**
     * Debounced (300 ms) autocomplete fetch; clears suggestions at 2
     * characters or fewer.
     */
    function handleInput() {
        if (debounceTimer) clearTimeout(debounceTimer);
        debounceTimer = setTimeout(function() {
            if (!selectedEngine.autocomplete_url) return;
            if (input.value.length <= 2) {
                setAutocomplete([]);
                return;
            }
            const params = new URLSearchParams({
                query: input.value,
                autocomplete_url: selectedEngine.autocomplete_url
            });
            fetch('search/autocomplete?' + params.toString())
                .then(function(res) {
                    if (res.ok) res.json().then(setAutocomplete);
                })
                .catch(function(e) {
                    console.error('could not fetch autocomplete suggestions:', e);
                    // keep existing suggestions
                });
        }, 300);
    }

    // --- dashboard tile filter ---

    /**
     * Normalizes for matching: runs of non-word characters become one
     * space (Unicode-aware), trimmed + lowercased — "sub-one" matches
     * "Sub One".
     * @param {string} s - raw text
     * @returns {string} normalized text
     */
    function normalize(s) {
        return s.replace(/[^\p{L}\p{N}_]+/gu, ' ').trim().toLowerCase();
    }

    /**
     * A tile element's own searchable text: the textContent of its
     * .tile-title / .tile-subtitle elements. el is the tile itself (the
     * a.tile / button.tile), never the .tile-wrap wrapper, so popup
     * descendants are not included (the popup heading is not a
     * .tile-title).
     * @param {Element} el - the a.tile / button.tile element
     * @returns {string} normalized search text
     */
    function tileText(el) {
        const texts = Array.prototype.map.call(
            el.querySelectorAll('.tile-title, .tile-subtitle'),
            function(el) { return el.textContent; }
        );
        return normalize(texts.join(' '));
    }

    /**
     * Clears the [hidden] flags filterTile set anywhere in the subtree:
     * an empty filter shows everything, and a menu kept via its own title
     * match shows its full menu (old app: filterTile returns the
     * unfiltered tile).
     * @param {Element} el - subtree root
     */
    function unhideTree(el) {
        el.hidden = false;
        Array.prototype.forEach.call(el.querySelectorAll('[hidden]'), function(d) {
            d.hidden = false;
        });
    }

    /**
     * Recursively filters one tile node (a direct child of a .tiles or
     * .tile-popup-grid container) — old app: filterTile (+page.svelte).
     * A menu tile (.tile-wrap) recurses into its popup grid and stays
     * visible when any child matches (children filtered); when only the
     * menu tile's own title/subtitle matches, it stays with its full
     * menu. A plain tile stays when its own text matches.
     * @param {Element} node - a.tile or div.tile-wrap
     * @param {string} filter - normalized filter, non-empty
     * @returns {boolean} true when the tile stays visible
     */
    function filterTile(node, filter) {
        if (!node.classList.contains('tile-wrap')) {
            return tileText(node).indexOf(filter) !== -1;
        }
        const tile = node.querySelector(':scope > .tile');
        const popup = node.querySelector(':scope > .tile-popup');
        if (!tile || !popup) {
            return false;
        }
        const grid = popup.querySelector(':scope > .tile-popup-grid');
        let childVisible = 0;
        if (grid) {
            Array.prototype.forEach.call(grid.children, function(child) {
                const show = filterTile(child, filter);
                child.hidden = !show;
                if (show) childVisible++;
            });
        }
        if (childVisible > 0) {
            // a matching sub-tile keeps the menu, with filtered children
            return true;
        }
        if (tileText(tile).indexOf(filter) !== -1) {
            // own title/subtitle match keeps the tile with its full menu
            unhideTree(popup);
            return true;
        }
        return false;
    }

    /**
     * Hides tiles not matching the filter (only when the engine has
     * filter_dashboard); sections with zero visible tiles are dropped.
     * Filtering recurses into menu popups (filterTile).
     */
    function updateFilter() {
        const filter = selectedEngine.filter_dashboard ? normalize(input.value) : '';
        Array.prototype.forEach.call(document.querySelectorAll('.dashboard .tiles'), function(container) {
            let visible = 0;
            Array.prototype.forEach.call(container.children, function(child) {
                let show;
                if (filter === '') {
                    show = true;
                    unhideTree(child);
                } else {
                    show = filterTile(child, filter);
                    child.hidden = !show;
                }
                if (show) visible++;
            });
            container.closest('.section').hidden = visible === 0;
        });
    }

    input.addEventListener('input', function() {
        handleInput();
        updateFilter();
    });

    // --- submit ---

    form.addEventListener('submit', function(e) {
        e.preventDefault();
        if (!selectedEngine.search_url) return;
        // Native submit, bypassing this handler and constraint
        // validation.
        HTMLFormElement.prototype.submit.call(form);
        input.value = '';
        updateFilter();
    });
})();
