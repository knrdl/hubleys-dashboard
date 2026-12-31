/**
 * @file Stopwatch page: start/pause/round/stop over a 100 ms tick, with a
 * rounds list and a beforeunload warning while running.
 */
(function() {
    'use strict';

    const root = document.getElementById('stopwatch-root');
    if (!root) return;

    // --- helpers ---

    function zeroPadded(n) {
        return n >= 10 ? n.toString() : '0' + n;
    }

    /**
     * Formats milliseconds as mm:ss.t under an hour, else hh:mm:ss.
     * @param {number} millisecs - elapsed milliseconds
     * @returns {string} the formatted time
     */
    function formatTime(millisecs) {
        const hh = zeroPadded(Math.floor(millisecs / 1000 / 60 / 60));
        const mm = zeroPadded(Math.floor(millisecs / 1000 / 60) % 60);
        const ss = zeroPadded(Math.floor(millisecs / 1000) % 60);
        const t = Math.floor(millisecs / 100).toString().slice(-1);
        if (hh === '00') return mm + ':' + ss + '.' + t;
        return hh + ':' + mm + ':' + ss;
    }

    const timeEl = document.getElementById('sw-time');
    const satellite = document.getElementById('sw-satellite');
    const startBtn = document.getElementById('sw-start');
    const startLabel = document.getElementById('sw-start-label');
    const pauseBtn = document.getElementById('sw-pause');
    const pauseLabel = document.getElementById('sw-pause-label');
    const roundBtn = document.getElementById('sw-round');
    const stopBtn = document.getElementById('sw-stop');
    const roundsBody = document.getElementById('sw-rounds');

    // ms; null = never started
    let lapse = null;
    let rounds = [];
    let intervalHandler = null;
    let isPaused = false;

    function isRunning() {
        return intervalHandler !== null;
    }

    function render() {
        const running = isRunning();
        timeEl.textContent = formatTime(lapse || 0);
        if (running) {
            satellite.removeAttribute('hidden');
        } else {
            satellite.setAttribute('hidden', '');
        }
        if (running) {
            // one revolution per minute
            const fraction = (((lapse || 0) / 1000) % 60) / 60;
            satellite.setAttribute('transform', 'rotate(' + (fraction * 360) + ')');
        }
        startBtn.hidden = running;
        pauseBtn.hidden = !running;
        startLabel.textContent = lapse !== null ? startBtn.dataset.labelRestart : startBtn.dataset.labelStart;
        pauseLabel.textContent = isPaused ? pauseBtn.dataset.labelContinue : pauseBtn.dataset.labelPause;
        roundBtn.disabled = !running || isPaused;
        stopBtn.disabled = !running;
    }

    /**
     * Appends a round row (absolute time, plus the delta to the previous
     * round); rows are never re-rendered, so only the new row gets the
     * animation class.
     * @param {number} round - captured lapse in ms
     * @param {number} idx - index in the rounds array
     */
    function appendRoundRow(round, idx) {
        const tr = document.createElement('tr');
        tr.className = 'round-enter';
        const th = document.createElement('th');
        th.scope = 'row';
        th.textContent = formatTime(round);
        const td = document.createElement('td');
        if (idx > 0) {
            td.textContent = '+' + formatTime(round - rounds[idx - 1]);
        }
        tr.appendChild(th);
        tr.appendChild(td);
        roundsBody.appendChild(tr);
    }

    function tick() {
        if (!isPaused && lapse !== null) {
            lapse += 100;
            render();
        }
    }

    /**
     * Warns before navigating away while running. Attached on Start,
     * removed on Stop — a permanent listener would also keep the page out
     * of Firefox's back/forward cache. Browsers ignore custom message text.
     * @param {BeforeUnloadEvent} e - the beforeunload event
     */
    function warnBeforeUnload(e) {
        e.preventDefault();
        e.returnValue = '';
    }

    startBtn.addEventListener('click', function() {
        lapse = 0;
        rounds = [];
        roundsBody.textContent = '';
        isPaused = false;
        if (intervalHandler !== null) clearInterval(intervalHandler);
        intervalHandler = setInterval(tick, 100);
        window.addEventListener('beforeunload', warnBeforeUnload);
        render();
    });

    pauseBtn.addEventListener('click', function() {
        isPaused = !isPaused;
        render();
    });

    roundBtn.addEventListener('click', function() {
        if (lapse !== null) {
            rounds.push(lapse);
            appendRoundRow(lapse, rounds.length - 1);
        }
    });

    stopBtn.addEventListener('click', function() {
        if (intervalHandler !== null) clearInterval(intervalHandler);
        intervalHandler = null;
        isPaused = false;
        window.removeEventListener('beforeunload', warnBeforeUnload);
        render();
    });

    render();
})();
