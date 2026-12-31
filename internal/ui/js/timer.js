/**
 * @file Timer page: hh/mm/ss input, countdown with progress ring and a
 * WebAudio alarm at zero; beforeunload warning while active.
 */
(function() {
    'use strict';

    const root = document.getElementById('timer-root');
    if (!root) return;

    // --- helpers ---

    function zeroPadded(n) {
        return n >= 10 ? n.toString() : '0' + n;
    }

    /**
     * Formats milliseconds as mm:ss.t under an hour, else hh:mm:ss.
     * @param {number} millisecs - remaining milliseconds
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

    const timeEl = document.getElementById('timer-time');
    const progress = document.getElementById('timer-progress');
    const blinkWrap = document.getElementById('timer-blink');
    const setup = document.getElementById('timer-setup');
    const controls = document.getElementById('timer-controls');
    const startBtn = document.getElementById('timer-start');
    const pauseBtn = document.getElementById('timer-pause');
    const pauseIconPause = document.getElementById('timer-pause-icon-pause');
    const pauseIconPlay = document.getElementById('timer-pause-icon-play');
    const stopBtn = document.getElementById('timer-stop');
    const inputs = {
        hh: document.getElementById('timer-hh'),
        mm: document.getElementById('timer-mm'),
        ss: document.getElementById('timer-ss')
    };

    let remaining = 0;
    let total = 0;
    let intervalHandler = null;
    let isPaused = false;
    let alarmOn = false;
    let alarmTimer = null;
    let audioCtx = null;
    // input id -> last valid value
    const previous = {};

    function isRunning() {
        return intervalHandler !== null;
    }

    function num(input) {
        const v = parseInt(input.value, 10);
        return isNaN(v) ? 0 : v;
    }

    function totalMs() {
        return (num(inputs.hh) * 3600 + num(inputs.mm) * 60 + num(inputs.ss)) * 1000;
    }

    function render() {
        const running = isRunning();
        timeEl.textContent = formatTime(remaining);
        if (running) {
            progress.removeAttribute('hidden');
        } else {
            progress.setAttribute('hidden', '');
        }
        if (running && total > 0) {
            const fraction = remaining / total;
            progress.setAttribute('stroke-dasharray', (fraction * 2 * Math.PI * 42) + ' 999');
        }
        setup.hidden = running || alarmOn;
        controls.hidden = !(running || alarmOn);
        pauseBtn.hidden = alarmOn;
        pauseIconPause.hidden = isPaused;
        pauseIconPlay.hidden = !isPaused;
        startBtn.disabled = totalMs() < 1;
    }

    /**
     * Creates/resumes the AudioContext inside the Start click so autoplay
     * policy allows the later alarm (a data-URI WAV would be blocked by
     * the CSP default-src 'self').
     */
    function ensureAudio() {
        try {
            if (!audioCtx) {
                const Ctx = window.AudioContext || window.webkitAudioContext;
                if (!Ctx) return;
                audioCtx = new Ctx();
            }
            if (audioCtx.state === 'suspended') audioCtx.resume();
        } catch (e) {
            console.error('could not start audio context:', e);
        }
    }

    /**
     * One 200 ms 880 Hz sine beep, faded out to avoid a click.
     */
    function beep() {
        if (!audioCtx) return;
        try {
            const t = audioCtx.currentTime;
            const osc = audioCtx.createOscillator();
            osc.type = 'sine';
            osc.frequency.setValueAtTime(880, t);
            const gain = audioCtx.createGain();
            gain.gain.setValueAtTime(0.5, t);
            gain.gain.setValueAtTime(0.5, t + 0.15);
            // avoid a click
            gain.gain.linearRampToValueAtTime(0, t + 0.2);
            osc.connect(gain);
            gain.connect(audioCtx.destination);
            osc.start(t);
            osc.stop(t + 0.2);
        } catch (e) {
            console.error('could not play alarm beep:', e);
        }
    }

    function startAlarm() {
        alarmOn = true;
        blinkWrap.classList.add('blink');
        beep();
        alarmTimer = setInterval(beep, 750);
        render();
    }

    function stopAlarm() {
        alarmOn = false;
        if (alarmTimer !== null) {
            clearInterval(alarmTimer);
            alarmTimer = null;
        }
        blinkWrap.classList.remove('blink');
    }

    function tick() {
        if (!isPaused) {
            remaining = Math.max(0, remaining - 100);
        }
        if (remaining <= 0) {
            clearInterval(intervalHandler);
            intervalHandler = null;
            startAlarm();
        }
        render();
    }

    /**
     * Warns before navigating away while the timer is active (a ringing
     * alarm would be killed silently). Attached on Start, removed on Stop.
     * Browsers ignore custom message text.
     * @param {BeforeUnloadEvent} e - the beforeunload event
     */
    function warnBeforeUnload(e) {
        e.preventDefault();
        e.returnValue = '';
    }

    try {
        const saved = localStorage.getItem('hubleys:clock:timer-value');
        if (saved) {
            const parts = JSON.parse(saved);
            inputs.hh.value = parts[0] || 0;
            inputs.mm.value = parts[1] || 0;
            inputs.ss.value = parts[2] || 0;
        }
    } catch (e) {
        console.error('could not restore saved timer value:', e);
    }

    // The up chevron wraps 59 -> 0 and carries into the parent input
    // (mm -> hh, ss -> mm); the down chevron clamps at 0.
    Array.prototype.forEach.call(root.querySelectorAll('.clock-numinput-btn'), function(btn) {
        btn.addEventListener('click', function() {
            const input = document.getElementById(btn.dataset.input);
            const delta = parseInt(btn.dataset.delta, 10);
            let v = num(input) + delta;
            if (delta > 0 && v === 60) {
                v = 0;
                if (btn.dataset.overflow) {
                    const target = document.getElementById(btn.dataset.overflow);
                    target.value = num(target) + 1;
                    previous[target.id] = num(target);
                }
            } else if (v < 0) {
                v = 0;
            }
            input.value = v;
            previous[input.id] = v;
            render();
        });
    });

    // Values outside 0..60 revert to the previous valid value; an
    // emptied field is allowed and counts as 0. Listens on 'input' so
    // the Start button's disabled state tracks every keystroke.
    Object.keys(inputs).forEach(function(k) {
        const input = inputs[k];
        previous[input.id] = num(input);
        input.addEventListener('input', function() {
            if (input.value !== '') {
                const v = parseInt(input.value, 10);
                if (isNaN(v) || v < 0 || v > 60) {
                    input.value = previous[input.id];
                } else {
                    previous[input.id] = v;
                }
            }
            render();
        });
    });

    startBtn.addEventListener('click', function() {
        const value = totalMs();
        if (value < 1) return;
        // create/resume the AudioContext inside the gesture
        ensureAudio();
        try {
            localStorage.setItem('hubleys:clock:timer-value',
                JSON.stringify([num(inputs.hh), num(inputs.mm), num(inputs.ss)]));
        } catch (e) {
            console.error('could not save timer value:', e);
        }
        total = remaining = value;
        isPaused = false;
        stopAlarm();
        if (intervalHandler !== null) clearInterval(intervalHandler);
        intervalHandler = setInterval(tick, 100);
        window.addEventListener('beforeunload', warnBeforeUnload);
        render();
    });

    pauseBtn.addEventListener('click', function() {
        isPaused = !isPaused;
        render();
    });

    stopBtn.addEventListener('click', function() {
        if (intervalHandler !== null) clearInterval(intervalHandler);
        intervalHandler = null;
        isPaused = false;
        stopAlarm();
        window.removeEventListener('beforeunload', warnBeforeUnload);
        render();
    });

    render();
})();
