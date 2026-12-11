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
var LiveView = (function () {
    var POLL_MS = 1000;
    var QUIET_MS = 3000;    // after our own write: wait, then take a new baseline
    var BANNER_MS = 4000;

    var path = null;        // file being watched
    var baseline = null;    // stamp of the version now drawn
    var gridEl = null;      // grid element the baseline belongs to
    var quietUntil = 0;
    var timer = null;
    var busy = false;

    function grid() { return document.getElementById('seq-step-grid'); }

    function stop() {
        if (timer) clearInterval(timer);
        timer = null; path = null; baseline = null; gridEl = null;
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

    function redraw(g) {
        var q = new URLSearchParams({
            path: g.dataset.seqPath,
            pgm: g.dataset.seqPgm || '',
            tsig: g.dataset.seqTsig || '4_4',
            division: g.dataset.seqDivision || '24',
            track: trackValue()
        });
        htmx.ajax('GET', '/sequence?' + q.toString(), { target: '#sequence-grid', swap: 'innerHTML' });
        showBanner('Updated by another program');
    }

    function showBanner(text) {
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
        b._hideTimer = setTimeout(function () { b.hidden = true; }, BANNER_MS);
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
                    baseline = data.stamp;
                    redraw(g);
                }
            })
            .catch(function () {})
            .then(function () { busy = false; });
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
