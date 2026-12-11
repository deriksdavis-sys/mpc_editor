// Low-vision helpers. Loaded on every page after sequencer.js.
//
// LowVision.setPosition(bar, beat, step) writes the playhead position as large
// text ("Bar 3 · Beat 2 · Step 1", all 1-based) into #lv-position, which is
// visible only in low-vision mode. LowVision.scale() is the current --ui-scale.
var LowVision = (function () {
    function el() { return document.getElementById('lv-position'); }

    function setPosition(bar, beat, step) {
        var e = el();
        if (!e) return;
        e.textContent = 'Bar ' + bar + ' · Beat ' + beat + ' · Step ' + step;
    }

    function clearPosition() {
        var e = el();
        if (e) e.textContent = '';
    }

    // Steps per bar and per beat for the grid now on the page, from its data-seq-* attributes.
    function gridShape() {
        var grid = document.getElementById('seq-step-grid');
        if (!grid) return null;
        var tsParts = (grid.dataset.seqTsig || '4_4').split('_');
        var beatsPerBar = parseInt(tsParts[0]) || 4;
        var beatDenom = parseInt(tsParts[1]) || 4;
        var ticksPerStep = parseInt(grid.dataset.seqDivision) || 24;
        var stepsPerBar = Math.max(1, Math.round((beatsPerBar * 384 / beatDenom) / ticksPerStep));
        return { stepsPerBar: stepsPerBar, stepsPerBeat: Math.max(1, stepsPerBar / beatsPerBar) };
    }

    // Converts a 0-based fractional global step to a 1-based bar / beat / step.
    function positionFromStep(fractionalStep) {
        var shape = gridShape();
        if (!shape) return null;
        var s = Math.max(0, Math.floor(fractionalStep));
        var inBar = s % shape.stepsPerBar;
        return {
            bar: Math.floor(s / shape.stepsPerBar) + 1,
            beat: Math.floor(inBar / shape.stepsPerBeat) + 1,
            step: Math.floor(inBar % shape.stepsPerBeat) + 1,
        };
    }

    function scale() {
        var v = parseFloat(getComputedStyle(document.body).getPropertyValue('--ui-scale'));
        return v > 0 ? v : 1;
    }

    return {
        setPosition: setPosition,
        clearPosition: clearPosition,
        positionFromStep: positionFromStep,
        scale: scale,
    };
})();

// Live view: redraws the open sequence when another program changes its file
// (for example a copy from the MPC's card in Explorer). Polls
// GET /api/file/stamp once a second while #seq-step-grid is in the page.
// Runs in normal mode too. The editor's own writes call LiveView.ownWrite()
// first, so they do not count as "another program".
// lvBanner shows a large message fixed at the bottom of the page for 4 s.
function lvBanner(text, ms) {
    var b = document.getElementById('lv-banner');
    if (!b) {
        b = document.createElement('div');
        b.id = 'lv-banner';
        b.className = 'lv-banner';
        b.setAttribute('role', 'status');
        document.body.appendChild(b);
    }
    b.textContent = text;
    b.hidden = false;
    clearTimeout(b._hideTimer);
    b._hideTimer = setTimeout(function () { b.hidden = true; }, ms || 4000);
}

var LiveView = (function () {
    var POLL_MS = 1000;
    var QUIET_MS = 3000;    // after our own write: wait, then take a new baseline

    var path = null;        // file being watched
    var baseline = null;    // stamp of the version now drawn
    var gridEl = null;      // grid element the baseline belongs to
    var quietUntil = 0;
    var timer = null;
    var busy = false;

    var params = null;      // pgm, tsig, division of the last good grid, for redraws after an error

    // The watched element: the step grid, or the error box that stands in
    // for it while the file cannot be read (it keeps the path, so watching
    // goes on and the grid comes back when the file is whole).
    function grid() {
        var g = document.getElementById('seq-step-grid');
        if (g) {
            params = { pgm: g.dataset.seqPgm || '', tsig: g.dataset.seqTsig || '4_4',
                       division: g.dataset.seqDivision || '24' };
            return g;
        }
        var e = document.getElementById('seq-error');
        return (e && e.dataset.seqPath) ? e : null;
    }

    function stop() {
        if (timer) clearInterval(timer);
        timer = null; path = null; baseline = null; gridEl = null; params = null;
    }

    function watch(p) {
        if (!p) return;
        if (timer && p === path) return;
        stop();
        path = p;
        timer = setInterval(tick, POLL_MS);
    }

    function ownWrite() {
        baseline = null;
        quietUntil = Date.now() + QUIET_MS;
    }

    function trackValue() {
        var sel = document.getElementById('seq-track-select');
        if (sel) return sel.value;
        var g = grid();
        return (g && g.dataset.seqTrack) || '-1';
    }

    // redraw fetches the new version. stamp is the file stamp that caused it;
    // it becomes the baseline of the new drawing, so a change made while the
    // redraw ran is still seen. Polling waits (busy) until the swap is done.
    function redraw(g, stamp) {
        var p = params || { pgm: '', tsig: '4_4', division: '24' };
        var q = new URLSearchParams({
            path: g.dataset.seqPath,
            pgm: p.pgm,
            tsig: p.tsig,
            division: p.division,
            track: trackValue()
        });
        htmx.ajax('GET', '/sequence?' + q.toString(), { target: '#sequence-grid', swap: 'innerHTML' })
            .then(function () {
                gridEl = grid();
                baseline = stamp;
                if (document.getElementById('seq-step-grid')) {
                    lvBanner('Updated by another program');
                } else if (document.getElementById('seq-error')) {
                    lvBanner('The file cannot be read now. It is probably still being written. Waiting.');
                }
            })
            .catch(function () {})
            .then(function () { busy = false; });
    }

    function tick() {
        var g = grid();
        if (!g || g.dataset.seqPath !== path) { stop(); return; }
        if (busy || Date.now() < quietUntil) return;
        if (g !== gridEl) { gridEl = g; baseline = null; }  // new grid drawn: re-baseline
        busy = true;
        fetch('/api/file/stamp?path=' + encodeURIComponent(path), { cache: 'no-store' })
            .then(function (r) { return r.ok ? r.json() : null; })
            .then(function (data) {
                if (!data || !data.stamp) return;
                if (grid() !== g || Date.now() < quietUntil) return;  // page changed meanwhile
                if (baseline === null) { baseline = data.stamp; return; }
                if (data.stamp !== baseline) {
                    redraw(g, data.stamp);
                    return true;  // redraw clears busy when its swap is done
                }
            })
            .catch(function () {})
            .then(function (redrawing) { if (!redrawing) busy = false; });
    }

    function startIfGrid() {
        var g = grid();
        if (g && g.dataset.seqPath) watch(g.dataset.seqPath);
    }

    document.addEventListener('DOMContentLoaded', startIfGrid);
    document.addEventListener('htmx:afterSwap', startIfGrid);
    document.addEventListener('htmx:beforeRequest', function (e) {
        var p = e.detail && e.detail.pathInfo && e.detail.pathInfo.requestPath;
        if (p && p.indexOf('/sequence/update') === 0) ownWrite();
    });

    return { watch: watch, stop: stop, ownWrite: ownWrite };
})();

// MPCLink: plays the open sequence on the MPC over MIDI and shows the play
// position in the large readout (LowVision.setPosition) while it plays.
var MPCLink = (function () {
    var POLL_MS = 250;
    var timer = null;

    function post(url, form) {
        return fetch(url, { method: 'POST', body: new URLSearchParams(form || {}) })
            .then(function (r) {
                return r.json().catch(function () { return {}; }).then(function (j) { return { ok: r.ok, body: j }; });
            });
    }

    function ticksPerStep() {
        var g = document.getElementById('seq-step-grid');
        return (g && parseInt(g.dataset.seqDivision)) || 24;
    }

    // "BBB.bb.TT" → bar, beat, step (all 1-based).
    function showPos(pos) {
        var m = /^(\d+)\.(\d+)\.(\d+)$/.exec(pos || '');
        if (!m) return;
        var tick = parseInt(m[3], 10);
        LowVision.setPosition(parseInt(m[1], 10), parseInt(m[2], 10), Math.floor(tick / ticksPerStep()) + 1);
    }

    function stopPolling() {
        if (timer) clearInterval(timer);
        timer = null;
        LowVision.clearPosition();
    }

    function poll() {
        fetch('/api/midi/status', { cache: 'no-store' })
            .then(function (r) { return r.json(); })
            .then(function (st) {
                if (st.playing) showPos(st.pos);
                else stopPolling();
            })
            .catch(stopPolling);
    }

    function play(path) {
        return post('/api/midi/play', { path: path }).then(function (res) {
            if (!res.ok) {
                lvBanner(res.body.error || 'Could not play on the MPC', 8000);
                return;
            }
            if (timer) clearInterval(timer);
            timer = setInterval(poll, POLL_MS);
        });
    }

    function stop() {
        return post('/api/midi/stop').then(stopPolling);
    }

    return { play: play, stop: stop };
})();

// MIDISettings fills the MIDI port choices in the Settings form and saves them.
var MIDISettings = (function () {
    var initial = null;

    function sel(id) { return document.getElementById(id); }

    function fillSelect(el, names, saved, found) {
        el.innerHTML = '';
        var none = document.createElement('option');
        none.value = '';
        none.textContent = '(none)';
        el.appendChild(none);
        names.forEach(function (name) {
            var o = document.createElement('option');
            o.value = name;
            o.textContent = name;
            el.appendChild(o);
        });
        if (saved && !found) {
            var missing = document.createElement('option');
            missing.value = saved;
            missing.textContent = saved + ' (not found)';
            el.appendChild(missing);
        }
        el.value = saved || '';
    }

    function current() {
        return { in: sel('settings-midi-in').value, out: sel('settings-midi-out').value,
                 channel: sel('settings-midi-channel').value };
    }

    function fill() {
        if (!sel('settings-midi-in')) return;
        fetch('/api/midi/devices', { cache: 'no-store' })
            .then(function (r) { return r.json(); })
            .then(function (d) {
                if (d.error) { sel('settings-midi-msg').textContent = d.error; return; }
                fillSelect(sel('settings-midi-in'), d.inputs || [], d.in, d.inFound);
                fillSelect(sel('settings-midi-out'), d.outputs || [], d.out, d.outFound);
                sel('settings-midi-channel').value = String(d.channel || 1);
                initial = current();
            });
    }

    function changed() {
        if (!initial || !sel('settings-midi-in')) return false;
        var c = current();
        return c.in !== initial.in || c.out !== initial.out || c.channel !== initial.channel;
    }

    // Resolves to true when the ports opened; shows the error in the form otherwise.
    function save() {
        return fetch('/api/midi/select', { method: 'POST', body: new URLSearchParams(current()) })
            .then(function (r) { return r.json().then(function (j) { return { ok: r.ok, body: j }; }); })
            .then(function (res) {
                if (res.ok) return true;
                sel('settings-midi-msg').textContent = res.body.error || 'Could not open the MIDI port';
                return false;
            });
    }

    document.addEventListener('htmx:afterSwap', fill);
    return { fill: fill, changed: changed, save: save };
})();
