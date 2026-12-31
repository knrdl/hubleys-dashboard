/**
 * @file Applies the theme before first paint to prevent a flash of the
 * wrong theme (render-blocking by design, loaded in <head>).
 */
(function() {
    function updateTheme() {
        const setting = document.documentElement.dataset.themeSetting || 'system';
        const effective = setting === 'system'
            ? (window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')
            : setting;
        document.documentElement.dataset.theme = effective;
    }
    updateTheme();
    window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', updateTheme);
})();
