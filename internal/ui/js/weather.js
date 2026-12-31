/**
 * @file Weather detail page: locale-formats the server-rendered values
 * and syncs the chart cursors with hovered forecast rows.
 */
(function() {
    'use strict';

    const root = document.getElementById('weather-root');
    if (!root) return;

    const lang = document.documentElement.lang || undefined;

    // --- locale-formatted values ---

    Array.prototype.forEach.call(root.querySelectorAll('.weather-date[data-ts]'), function(el) {
        const d = new Date(parseInt(el.dataset.ts, 10) * 1000);
        el.textContent = d.toLocaleDateString(lang, {
            year: '2-digit', month: '2-digit', day: '2-digit'
        });
        el.dateTime = d.toISOString();
    });

    Array.prototype.forEach.call(root.querySelectorAll('.weather-time[data-ts]'), function(el) {
        const d = new Date(parseInt(el.dataset.ts, 10) * 1000);
        el.textContent = d.toLocaleTimeString(lang, {
            hour: '2-digit', minute: '2-digit'
        });
        el.dateTime = d.toISOString();
    });

    Array.prototype.forEach.call(root.querySelectorAll('.weather-day-label[data-ts]'), function(el) {
        const d = new Date(parseInt(el.dataset.ts, 10) * 1000);
        el.textContent = d.toLocaleString(lang, { day: '2-digit' });
    });

    Array.prototype.forEach.call(root.querySelectorAll('[data-pressure]'), function(el) {
        el.textContent = parseInt(el.dataset.pressure, 10).toLocaleString(lang);
    });
    Array.prototype.forEach.call(root.querySelectorAll('[data-km]'), function(el) {
        el.textContent = parseInt(el.dataset.km, 10).toLocaleString(lang);
    });

    // --- hover sync between table rows and charts ---

    const charts = root.querySelectorAll('.weather-chart');

    /**
     * Moves every chart's cursor to forecast entry idx and reveals it.
     * @param {number} idx - the row's data-idx
     */
    function select(idx) {
        Array.prototype.forEach.call(charts, function(svg) {
            const entryW = parseFloat(svg.dataset.entryw);
            const cursor = svg.querySelector('.weather-chart-cursor');
            // 40 = padL, see buildChart in internal/ui/weather.go
            cursor.setAttribute('x', 40 + idx * entryW);
            cursor.removeAttribute('hidden');
        });
    }

    function clearSelection() {
        Array.prototype.forEach.call(root.querySelectorAll('.weather-chart-cursor'), function(cursor) {
            cursor.setAttribute('hidden', '');
        });
    }

    Array.prototype.forEach.call(root.querySelectorAll('.weather-row'), function(tr) {
        tr.addEventListener('mouseenter', function() {
            select(parseInt(tr.dataset.idx, 10));
        });
    });

    const tbody = document.getElementById('weather-forecast-body');
    if (tbody) {
        tbody.addEventListener('mouseleave', clearSelection);
    }
})();
