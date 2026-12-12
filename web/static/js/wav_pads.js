// --- Pad layout on the sample (WAV) screen ---
//
// detail_wav.html shows the pads of the program open in the editor below the
// wave display. Dropping a sample on a pad uses the shared pad drop handler
// (drag_drop.js); the server saves the program at once, and saved() reports it.
var WavPads = (function() {
    function root() { return document.getElementById('wav-pads'); }

    function bank(n) {
        fetch('/partials/pad-grid?bank=' + n)
            .then(function(r) { return r.text(); })
            .then(function(html) {
                var grid = document.getElementById('wav-pad-grid');
                if (!grid) return;
                grid.innerHTML = html;
                if (typeof htmx !== 'undefined') htmx.process(grid);
                document.querySelectorAll('#wav-pads .wav-bank-btn').forEach(function(b) {
                    b.classList.toggle('active', b.getAttribute('data-bank') === String(n));
                });
            });
    }

    function showChooser() {
        var list = document.getElementById('wav-pads-picker');
        if (!list) return;
        fetch('/api/programs')
            .then(function(r) { return r.json(); })
            .then(function(programs) {
                if (!programs.length) {
                    list.textContent = 'There are no programs in the workspace. Use New to make one.';
                } else {
                    list.innerHTML = programs.map(function(p) {
                        return '<button type="button" class="btn-sm wav-pads-pick" data-path="' +
                            escapeAttr(p.path) + '">' + escapeHtml(p.name) + '</button>';
                    }).join(' ');
                    list.querySelectorAll('.wav-pads-pick').forEach(function(b) {
                        b.addEventListener('click', function() { choose(b.getAttribute('data-path')); });
                    });
                }
                list.hidden = false;
            });
    }

    // choose opens the program in the editor, then replaces only the pad
    // layout with the server's new one (the wave display stays as it is).
    function choose(path) {
        var wav = document.querySelector('.detail-wav');
        if (!wav) return;
        fetch('/program/open', {
            method: 'POST',
            headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
            body: 'path=' + encodeURIComponent(path)
        }).then(function(r) {
            if (!r.ok) throw new Error('open program: ' + r.status);
            return fetch('/detail?path=' + encodeURIComponent(wav.getAttribute('data-rel-path')));
        }).then(function(r) { return r.text(); })
          .then(function(html) {
            var fresh = new DOMParser().parseFromString(html, 'text/html').getElementById('wav-pads');
            var old = root();
            if (!fresh || !old) return;
            old.replaceWith(fresh);
            if (typeof htmx !== 'undefined') htmx.process(fresh);
        }).catch(function(err) {
            var list = document.getElementById('wav-pads-picker');
            if (list) list.textContent = 'The program could not be opened. ' + err.message;
        });
    }

    function saved(wavPath, padIndex) {
        var status = document.getElementById('wav-pads-status');
        var pgm = document.getElementById('wav-pad-program');
        if (!status || !pgm) return;
        var name = wavPath.split(/[\\/]/).pop().replace(/\.[^.]+$/, '');
        var label = String.fromCharCode(65 + Math.floor(padIndex / 16)) + ((padIndex % 16) + 1);
        status.textContent = 'Saved: ' + name + ' on pad ' + label + ' in ' + pgm.textContent;
    }

    return { bank: bank, showChooser: showChooser, choose: choose, saved: saved };
})();

