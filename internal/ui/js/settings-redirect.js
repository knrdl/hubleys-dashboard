/**
 * @file /settings interstitial: redirects to the last opened settings
 * tab from localStorage, falling back to the first tab.
 */
(function () {
    // Hardcoded tab list — keep in sync with settingsTabs in settings.go
    // (TestSettingsTabsJSListMatches guards).
    const TABS = ['background', 'dashboard', 'weather', 'system', 'admin', 'about'];
    let tab = null;
    try {
        tab = window.localStorage.getItem('hubleys:settings:last-tab');
    } catch (e) {
        console.error('could not read last settings tab:', e);
        tab = null;
    }
    if (tab && TABS.indexOf(tab) === -1) {
        // stale or crafted value — fall back to first tab
        tab = null;
    }
    window.location.replace('settings/' + (tab || 'background'));
})();
