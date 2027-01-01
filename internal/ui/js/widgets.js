/**
 * @file Header widgets: clock and weather, plus the dashboard's settings
 * link. Each widget no-ops when its element is absent (disabled in user
 * config).
 */
(function() {
    const relBase = document.documentElement.dataset.relBase || '';

    // Settings link: point it at the last opened tab (localStorage),
    // validated against this hardcoded list — keep it in sync with
    // settingsTabs in settings.go (TestSettingsTabsJSListMatches guards).
    // Stale entries keep the fallback href.
    const SETTINGS_TABS = ['background', 'dashboard', 'weather', 'system', 'admin', 'about'];
    const settingsLink = document.getElementById('header-settings-link');
    if (settingsLink) {
        let lastTab = null;
        try {
            lastTab = window.localStorage.getItem('hubleys:settings:last-tab');
        } catch (e) {
            console.error('could not read last settings tab:', e);
        }
        if (lastTab && SETTINGS_TABS.indexOf(lastTab) !== -1) {
            settingsLink.href = relBase + 'settings/' + lastTab;
        }
    }

    const clockEl = document.getElementById('clock-widget');
    const clockDisplay = document.getElementById('clock-display');
    if (clockEl && clockDisplay) {
        const userLang = document.documentElement.lang || undefined;

        function updateClock() {
            const now = new Date();
            clockDisplay.textContent = now.toLocaleDateString(userLang, {
                weekday: 'short', year: '2-digit', month: '2-digit',
                day: '2-digit', hour: '2-digit', minute: '2-digit'
            });
            clockDisplay.dateTime = now.toISOString();
            clockEl.title = now.toLocaleDateString(userLang, {
                weekday: 'long', year: 'numeric', month: 'long', day: 'numeric'
            });
        }
        updateClock();
        setInterval(updateClock, 1000);
    }

    const weatherEl = document.getElementById('weather-widget');
    if (weatherEl) {
        const REFRESH_MS = 15 * 60 * 1000;
        // The server-rendered widget is fresh as of page load; every
        // successful fetch moves this forward.
        let lastUpdate = Date.now();
        let inFlight = false;

        /**
         * Fetches weather/widget.html and swaps it in place of
         * #weather-widget; keeps the existing widget on error.
         */
        function refreshWeather() {
            if (inFlight) return;
            inFlight = true;
            fetch(relBase + 'weather/widget.html')
                .then(function(r) {
                    if (!r.ok) throw new Error('fetch failed');
                    return r.text();
                })
                .then(function(html) {
                    const el = document.getElementById('weather-widget');
                    if (el && html.trim()) {
                        el.outerHTML = html;
                        // The fetched fragment is rendered without the
                        // page's RelBase — fix its link for nested pages.
                        const fresh = document.getElementById('weather-widget');
                        if (fresh) fresh.setAttribute('href', relBase + 'weather');
                        lastUpdate = Date.now();
                    }
                })
                .catch(function(e) {
                    console.error('could not refresh weather widget:', e);
                })
                .then(function() { inFlight = false; });
        }

        // The placeholder carries .weather-loading until the first fetch;
        // a server-rendered widget does not need an initial refresh.
        if (weatherEl.querySelector('.weather-loading')) {
            refreshWeather();
        }

        setInterval(function() {
            if (document.hasFocus()) refreshWeather();
        }, REFRESH_MS);

        window.addEventListener('focus', function() {
            if (Date.now() - lastUpdate >= REFRESH_MS) refreshWeather();
        });
    }
})();
