/**
 * @file Weather settings page: a "Detect" button fills the lon/lat inputs
 * via the Geolocation API; without JS the manual inputs still work.
 */
(function() {
    const container = document.getElementById('weather-detect');
    if (!container || !navigator.geolocation) {
        return;
    }
    const lonInput = document.getElementById('weather-lon');
    const latInput = document.getElementById('weather-lat');
    const errorEl = document.getElementById('weather-detect-error');
    if (!lonInput || !latInput) {
        return;
    }

    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'settings-button';
    btn.textContent = container.getAttribute('data-label') || 'Detect';
    btn.addEventListener('click', function() {
        navigator.geolocation.getCurrentPosition(
            function(position) {
                lonInput.value = position.coords.longitude;
                latInput.value = position.coords.latitude;
                if (errorEl) {
                    errorEl.hidden = true;
                    errorEl.textContent = '';
                }
            },
            function(err) {
                if (errorEl) {
                    errorEl.textContent = err.message;
                    errorEl.hidden = false;
                }
            }
        );
    });
    container.appendChild(btn);
})();
