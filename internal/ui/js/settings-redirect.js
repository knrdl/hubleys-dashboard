/**
 * @file /settings interstitial: redirects to the last opened settings
 * tab from localStorage, falling back to the first tab.
 */
(function () {
    const el = document.querySelector('[data-settings-tabs]');
    const tabs = el ? el.getAttribute('data-settings-tabs').split(' ') : [];
    let tab = null;
    try {
        tab = window.localStorage.getItem('hubleys:settings:last-tab');
    } catch (e) {
        console.error('could not read last settings tab:', e);
        tab = null;
    }
    if (tab && tabs.indexOf(tab) === -1) {
        // stale or crafted value — fall back to first tab
        tab = null;
    }
    window.location.replace('settings/' + (tab || 'background'));
})();
