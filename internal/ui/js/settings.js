/**
 * @file Settings area: persists the last opened tab
 * (hubleys:settings:last-tab) and clears the stored background picks
 * when the background form is saved with changes.
 */
(function () {
    const current = document.querySelector('.settings-tabs a[aria-current="page"]');
    if (!current) {
        return;
    }
    const tab = current.getAttribute('href').replace(/^\.\//, '');
    try {
        window.localStorage.setItem('hubleys:settings:last-tab', tab);
    } catch (e) {
        console.error('could not save last settings tab:', e);
    }
})();

/**
 * Background-form save: clear the stored picks only when the form actually
 * changed (user decision), then re-submit via form.submit() — which does
 * not re-fire the submit event, so this cannot loop.
 */
(function () {
    function wireBgForm() {
        const bgForm = document.querySelector('.settings-bg-form');
        if (!bgForm) {
            return;
        }
        const fields = ['background', 'random-provider', 'unsplash-query', 'duration'];
        const initial = {};
        fields.forEach(function (name) {
            const el = bgForm.elements[name];
            initial[name] = el ? el.value : null;
        });
        bgForm.addEventListener('submit', function (e) {
            const changed = fields.some(function (name) {
                const el = bgForm.elements[name];
                return (el ? el.value : null) !== initial[name];
            });
            if (!changed) {
                return;
            }
            e.preventDefault();
            try {
                window.localStorage.removeItem('hubleys:background:random-image');
                window.localStorage.removeItem('hubleys:background:triangles-seed');
            } catch (err) {
                console.error('could not clear stored background picks:', err);
            }
            bgForm.submit();
        });
    }
    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', wireBgForm);
    } else {
        wireBgForm();
    }
})();
