/**
 * @file Weather detail page: locale-formats the server-rendered values
 * and syncs the chart cursors with hovered forecast rows.
 */
(function() {
    'use strict';

    const root = document.getElementById('weather-root');
    if (!root) return;

    const lang = document.documentElement.lang || undefined;

    // --- day boundaries (browser TZ) ---
    // The server emits raw timestamps only. The displayed dates are
    // browser-local (formatted below), so day boundaries are decided here
    // in the same timezone: a row/label is a new day when the browser-local
    // calendar day of its timestamp differs from the previous entry's.

    /**
     * @param {number} ts - epoch seconds
     * @returns {string} the browser-local calendar day key
     */
    function dayKey(ts) {
        return new Date(ts * 1000).toDateString();
    }

    // forecast entry timestamps in row order; all charts share this array
    const rowTimestamps = [];
    Array.prototype.forEach.call(root.querySelectorAll('.weather-row'), function(tr) {
        const cell = tr.querySelector('.weather-date[data-ts]');
        rowTimestamps.push(cell ? parseInt(cell.dataset.ts, 10) : 0);
    });

    // 8px top border (.weather-row-newday) on the first row of each local
    // day, except the very first row
    Array.prototype.forEach.call(root.querySelectorAll('.weather-row'), function(tr, i) {
        if (i === 0 || !rowTimestamps[i] || !rowTimestamps[i - 1]) {
            return;
        }
        tr.classList.toggle('weather-row-newday', dayKey(rowTimestamps[i]) !== dayKey(rowTimestamps[i - 1]));
    });

    // chart day labels at each local-day boundary, x = padL + i*entryW,
    // inserted before the cursor inside .weather-chart-labels
    // (40 = padL, see buildChart in internal/ui/weather.go)
    const SVG_NS = 'http://www.w3.org/2000/svg';
    Array.prototype.forEach.call(root.querySelectorAll('.weather-chart'), function(svg) {
        const entryW = parseFloat(svg.dataset.entryw);
        const labelsG = svg.querySelector('.weather-chart-labels');
        const cursor = svg.querySelector('.weather-chart-cursor');
        if (!entryW || !labelsG || !cursor) {
            return;
        }
        for (let i = 1; i < rowTimestamps.length; i++) {
            if (!rowTimestamps[i] || !rowTimestamps[i - 1]) {
                continue;
            }
            if (dayKey(rowTimestamps[i]) === dayKey(rowTimestamps[i - 1])) {
                continue;
            }
            const t = document.createElementNS(SVG_NS, 'text');
            t.setAttribute('class', 'weather-day-label');
            t.setAttribute('x', String(40 + i * entryW));
            t.setAttribute('y', '120');
            t.setAttribute('data-ts', String(rowTimestamps[i]));
            labelsG.insertBefore(t, cursor);
        }
    });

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
