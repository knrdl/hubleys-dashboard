/**
 * @file Analog clock page: rotates the SVG hands and fills the
 * date/time elements, ticking every 100 ms for a smooth second hand.
 */
(function() {
    'use strict';

    const root = document.getElementById('analog-clock');
    if (!root) return;

    const lang = document.documentElement.lang || undefined;
    const hourHand = document.getElementById('clock-hour-hand');
    const minuteHand = document.getElementById('clock-minute-hand');
    const secondHand = document.getElementById('clock-second-hand');
    const dateEl = document.getElementById('clock-date');
    const timeEl = document.getElementById('clock-time');

    function update() {
        const now = new Date();
        const s = now.getSeconds() + now.getMilliseconds() / 1000;
        const m = now.getMinutes() + s / 60;
        const h = (now.getHours() % 12) + m / 60;
        secondHand.setAttribute('transform', 'rotate(' + (s * 6) + ' 50 50)');
        minuteHand.setAttribute('transform', 'rotate(' + (m * 6) + ' 50 50)');
        hourHand.setAttribute('transform', 'rotate(' + (h * 30) + ' 50 50)');
        dateEl.textContent = now.toLocaleDateString(lang, {
            weekday: 'long', year: 'numeric', month: 'long', day: 'numeric'
        });
        timeEl.textContent = now.toLocaleTimeString(lang, {
            hour: '2-digit', minute: '2-digit', second: '2-digit'
        });
        dateEl.dateTime = now.toISOString();
        timeEl.dateTime = now.toISOString();
    }

    update();
    // smooth second-hand sweep
    setInterval(update, 100);
})();
