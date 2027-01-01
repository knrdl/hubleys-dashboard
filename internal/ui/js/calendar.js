/**
 * @file Calendar: formats the server-rendered entry list (locale dates,
 * yesterday/today/tomorrow labels, today highlight — ported from the old
 * app's CalendarList.svelte) and auto-refreshes the dashboard calendar
 * widget by fetching the rendered /calendar/widget.html fragment and
 * swapping it in — the same pattern as the weather widget
 * (/weather/widget.html in widgets.js).
 */
(function() {
    'use strict';

    const relBase = document.documentElement.dataset.relBase || '';
    const lang = document.documentElement.lang || undefined;

    // --- date helpers, ported from CalendarList.svelte ---

    // Local date plus dayDiff, as an ISO date string (old app's dateJump;
    // toISOString of the shifted local date, quirk kept for parity).
    function dateJump(dayDiff) {
        const date = new Date();
        date.setDate(date.getDate() + dayDiff);
        return date.toISOString().split('T')[0];
    }

    // A single-day event: same date part when timed, or dtend = dtstart + 1
    // day when all-day.
    function isSingleDayEvent(dtstart, dtend) {
        if (!dtstart || !dtend) return false;
        if (dtstart.indexOf('T') !== -1 || dtend.indexOf('T') !== -1) {
            return dtstart.split('T')[0] === dtend.split('T')[0];
        }
        const dat = new Date(dtstart);
        dat.setDate(dat.getDate() + 1);
        return dat.toISOString().split('T')[0] === dtend;
    }

    function isTodayContained(dtstart, dtend) {
        const today = dateJump(0);
        const start = dtstart ? dtstart.split('T')[0] : undefined;
        if (isSingleDayEvent(dtstart, dtend)) return start === today;
        const stop = dtend ? dtend.split('T')[0] : undefined;
        return start <= today && stop >= today;
    }

    const dateOptShort = { weekday: 'short', day: '2-digit', month: '2-digit' };
    const dateOptFull = { weekday: 'short', day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' };
    const timeOpt = { hour: '2-digit', minute: '2-digit' };

    function fmtDate(dt) {
        if (!dt) return '';
        if (dt.indexOf('T') !== -1) {
            return new Date(dt).toLocaleDateString(lang, dateOptFull);
        }
        return new Date(dt).toLocaleDateString(lang, { weekday: 'short', day: '2-digit', month: '2-digit', year: 'numeric' });
    }

    // --- list formatting ---

    function timeText(dtstart, dtend, labels) {
        if (isSingleDayEvent(dtstart, dtend)) {
            const date = (dtstart || dtend).split('T')[0];
            let label;
            if (date === dateJump(-1)) label = labels.yesterday;
            else if (date === dateJump(0)) label = labels.today;
            else if (date === dateJump(1)) label = labels.tomorrow;
            else label = new Date(dtstart).toLocaleDateString(lang, dateOptShort);
            let text = label;
            if (dtstart && dtstart.indexOf('T') !== -1 && dtend && dtend.indexOf('T') !== -1) {
                text += ' ' + new Date(dtstart).toLocaleTimeString(lang, timeOpt) +
                    ' – ' + new Date(dtend).toLocaleTimeString(lang, timeOpt);
            }
            return text;
        }
        if (dtstart && dtstart.indexOf('T') !== -1 && dtend && dtend.indexOf('T') !== -1) {
            return new Date(dtstart).toLocaleDateString(lang, dateOptFull) +
                ' – ' + new Date(dtend).toLocaleDateString(lang, dateOptFull);
        }
        return new Date(dtstart).toLocaleDateString(lang, dateOptShort) +
            ' – ' + new Date(dtend).toLocaleDateString(lang, dateOptShort);
    }

    function formatEntry(li, labels) {
        const time = li.querySelector('.calendar-time');
        if (time) {
            const dtstart = time.getAttribute('data-dtstart') || '';
            const dtend = time.getAttribute('data-dtend') || '';
            time.textContent = timeText(dtstart, dtend, labels);
            time.setAttribute('title', labels.from + ' ' + fmtDate(dtstart) + ' ' + labels.to + ' ' + fmtDate(dtend || dtstart));
        }
        const dot = li.querySelector('[data-calendar-dot]');
        if (dot) {
            const dtstart = time ? time.getAttribute('data-dtstart') || '' : '';
            const dtend = time ? time.getAttribute('data-dtend') || '' : '';
            const today = isTodayContained(dtstart, dtend);
            dot.classList.toggle('calendar-dot-today', today);
            if (today) {
                dot.setAttribute('title', labels.relevantToday);
            } else {
                dot.removeAttribute('title');
            }
        }
    }

    function formatList(root) {
        const lists = root.matches && root.matches('.calendar-list')
            ? [root]
            : Array.prototype.slice.call(root.querySelectorAll('.calendar-list'));
        Array.prototype.forEach.call(lists, function(list) {
            const labels = {
                yesterday: list.getAttribute('data-yesterday') || '',
                today: list.getAttribute('data-today') || '',
                tomorrow: list.getAttribute('data-tomorrow') || '',
                from: list.getAttribute('data-from') || '',
                to: list.getAttribute('data-to') || '',
                relevantToday: list.getAttribute('data-relevant-today') || ''
            };
            Array.prototype.forEach.call(list.querySelectorAll('.calendar-entry'), function(li) {
                formatEntry(li, labels);
            });
        });
    }

    formatList(document);

    // --- dashboard widget auto-refresh (no-op on pages without the widget) ---
    // Old app Widget.svelte: check every 10 s, refresh when visible and the
    // last update is older than 5 min; refresh immediately on mount when
    // only the placeholder was rendered or the failfast query reported
    // errors (a slow feed must not leave a false "missing calendars" banner
    // up for 5 min). The server answers 204 when the widget is disabled
    // or no calendars are allowed — then the section is hidden.

    const widget = document.getElementById('calendar-widget');
    if (widget) {
        const REFRESH_MS = 5 * 60 * 1000;
        const CHECK_MS = 10 * 1000;
        let lastUpdate = Date.now();
        let inFlight = false;

        function refreshCalendar() {
            if (inFlight) return;
            inFlight = true;
            fetch(relBase + 'calendar/widget.html')
                .then(function(r) {
                    if (!r.ok) throw new Error('fetch failed');
                    return r.text();
                })
                .then(function(html) {
                    const el = document.getElementById('calendar-widget');
                    if (!el) return;
                    if (!html.trim()) {
                        const sec = el.closest('.calendar-section');
                        if (sec) sec.hidden = true;
                        return;
                    }
                    el.outerHTML = html;
                    // The fragment is rendered without the page's RelBase —
                    // fix its link for nested pages.
                    const fresh = document.getElementById('calendar-widget');
                    if (fresh) {
                        fresh.setAttribute('href', relBase + 'calendar');
                        formatList(fresh);
                    }
                    lastUpdate = Date.now();
                })
                .catch(function(e) {
                    console.error('could not refresh calendar widget:', e);
                    // keep existing widget on error
                })
                .then(function() { inFlight = false; });
        }

        if (widget.querySelector('.calendar-loading') || widget.querySelector('.calendar-error')) {
            refreshCalendar();
        }

        setInterval(function() {
            if (document.hasFocus() && Date.now() - lastUpdate >= REFRESH_MS) refreshCalendar();
        }, CHECK_MS);

        window.addEventListener('focus', function() {
            if (Date.now() - lastUpdate >= REFRESH_MS) refreshCalendar();
        });
    }
})();
