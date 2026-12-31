/**
 * @file Static background image (mode "static"): applies the
 * shell-rendered data-bg-url via CSSOM — inline style= attributes are
 * CSP-forbidden.
 */
(function() {
    const el = document.querySelector('.bg-image[data-bg-url]');
    if (!el) {
        return;
    }
    const url = el.getAttribute('data-bg-url');
    if (!url) {
        return;
    }
    // CSS-escape the URL for the quoted url("...") value: a raw "
    // would terminate the CSS string early, and a raw \ is the CSS
    // escape character (a trailing \ would escape the closing
    // quote). The replace turns each " into \" and each \ into \\:
    // the pattern matches both characters, and the replacement is
    // a backslash plus $& (replace-speak for the matched character).
    el.style.backgroundImage = 'url("' + url.replace(/["\\]/g, '\\$&') + '")';
})();
