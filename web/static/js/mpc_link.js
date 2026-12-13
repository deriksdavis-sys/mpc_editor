// MPC Editor - MPC link: pad hits from the MPC move the editor's focus.
//
// GET /api/midi/hits streams each pad hit. On the program page the hit pad
// becomes the selected pad (the bank changes if needed); on the sequence
// page the grid cursor goes to the pad's row. The keyboard focus never moves.
// A hit also arms the pad: the next Enter on a WAV in the file list loads it
// to that pad on the load layer (keys 1-4 on a pad set it), then disarms.
// Escape disarms. The "Play sound" box makes the computer play the pad too.
// (var, not const, so tests can reach window.MpcLink.)

var MpcLink = (function() {
    var source = null;
    var armed = null; // { pad, label }
    var layer = parseInt(localStorage.getItem('mpc:layer'), 10) || 1;

    function soundOn() { return localStorage.getItem('mpc:sound') === '1'; }

    function setSound(on) {
        localStorage.setItem('mpc:sound', on ? '1' : '0');
    }

    function say(text) {
        if (typeof lvBanner === 'function') lvBanner(text, 6000);
    }

    function onSequencePage() {
        var g = document.getElementById('seq-step-grid');
        return !!g && g.offsetParent !== null;
    }

    function padButton(pad) {
        return document.querySelector('.pad-btn[data-pad-index="' + pad + '"]');
    }

    // --- armed pad ---

    function showArmed() {
        var st = document.getElementById('mpc-armed');
        if (st) {
            st.hidden = !armed;
            st.textContent = armed ? 'Next Enter loads to ' + armed.label + ', layer ' + layer : '';
        }
        document.querySelectorAll('.pad-btn.armed').forEach(function(b) { b.classList.remove('armed'); });
        var b = armed && padButton(armed.pad);
        if (b) b.classList.add('armed');
    }

    function arm(pad, label) { armed = { pad: pad, label: label }; showArmed(); }
    function disarm() { armed = null; showArmed(); }

    function setLayer(n) {
        layer = n;
        localStorage.setItem('mpc:layer', String(n));
        showArmed();
        say('Load layer ' + n);
    }

    // --- focus ---

    // selectPad selects pad on the program page, changing the bank first if
    // the pad is not shown. Keys.selectPad does not move the focus.
    function selectPad(pad) {
        var btn = padButton(pad);
        if (btn) { Keys.selectPad(btn); showArmed(); return; }
        var tab = document.querySelectorAll('.bank-tab')[Math.floor(pad / 16)];
        if (!tab) return;
        document.addEventListener('htmx:afterSettle', function done() {
            var b = padButton(pad);
            if (!b) return; // another swap; wait for the pad grid
            document.removeEventListener('htmx:afterSettle', done);
            Keys.selectPad(b);
            showArmed();
        });
        tab.click();
    }

    function playPad(pad, seq) {
        if (seq && typeof SequenceEditor !== 'undefined') SequenceEditor.previewPad(pad);
        else if (typeof AudioPlayer !== 'undefined') AudioPlayer.playAllPadLayers(pad);
    }

    // hit handles one pad hit: { note, velocity, pad, label, seqPad, seqLabel }.
    function hit(h) {
        var seq = onSequencePage();
        var pad = seq ? h.seqPad : h.pad;
        var label = seq ? h.seqLabel : h.label;
        if (pad < 0) {
            say('Note ' + h.note + ': no pad has this note. Open the same program as on the MPC.');
            return;
        }
        if (soundOn()) playPad(pad, seq);
        if (seq) SequenceEditor.focusPadRow(pad);
        else selectPad(pad);
        arm(pad, label);
    }

    // --- load from the keyboard ---

    function sampleName(path) {
        var base = path.split(/[\\/]/).pop().replace(/\.[^.]+$/, '');
        return base.length > 16 ? base.substring(0, 16) : base;
    }

    // loadArmed loads the WAV at path to the armed pad on the load layer and
    // disarms. Returns false when no pad is armed.
    function loadArmed(path) {
        if (!armed) return false;
        var a = armed;
        disarm();
        var body = 'path=' + encodeURIComponent(path) + '&pad=' + a.pad + '&mode=layer&layer=' + (layer - 1);
        fetch('/assign/path', {
            method: 'POST',
            headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
            body: body
        }).then(function(r) {
            if (!r.ok) return r.text().then(function(t) { say('Could not load the sample: ' + t.trim()); });
            var name = r.headers.get('X-Loaded') || sampleName(path);
            var was = r.headers.get('X-Replaced');
            say('Loaded ' + name + ' to pad ' + a.label + ', layer ' + layer + (was ? ' (was ' + was + ')' : ''));
            if (typeof AudioPlayer !== 'undefined') { AudioPlayer.clearCache(); AudioPlayer.invalidatePad(a.pad); }
            if (typeof refreshPadGridAndParams === 'function') refreshPadGridAndParams(a.pad);
        }).catch(function() { say('Could not load the sample'); });
        return true;
    }

    // --- connection ---

    function connect() {
        if (source) source.close();
        if (typeof EventSource === 'undefined') return;
        source = new EventSource('/api/midi/hits');
        source.onmessage = function(e) {
            var h;
            try { h = JSON.parse(e.data); } catch (err) { return; }
            hit(h);
        };
    }

    document.addEventListener('keydown', function(e) {
        if (e.key === 'Escape' && armed) disarm();
    });
    document.addEventListener('htmx:afterSettle', showArmed); // pad grid redrawn

    document.addEventListener('DOMContentLoaded', function() {
        var box = document.getElementById('mpc-sound');
        if (box) box.checked = soundOn();
        connect();
    });

    return {
        hit: hit,
        armedPad: function() { return armed ? armed.pad : -1; },
        loadArmed: loadArmed,
        setLayer: setLayer,
        setSound: setSound,
        reconnect: connect
    };
})();
