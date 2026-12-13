// MPC Editor - arrow keys.
//
// Sample pane (#file-nav): one Tab stop; Up/Down/Home/End move the
// highlight (folded groups are skipped); Enter opens (folder: go in; file:
// open on the right); Right goes into a folder; Left goes up one folder;
// Space plays a WAV (its preview button). Moving makes no sound.
// Pad grid: arrows move to the pad visually beside it and select it (no
// sound; Space plays the selected pad, as before).
// Bank buttons and detail tabs: Left/Right go to the neighbour and choose it.
// Keys typed in a text box are never taken.

const Keys = (function() {
    var pendingFocus = null; // after the file list is replaced: 'first' or {dir: name}

    function typing(el) {
        return el && (el.tagName === 'INPUT' || el.tagName === 'SELECT' ||
            el.tagName === 'TEXTAREA' || el.isContentEditable);
    }

    function stop(e) {
        e.preventDefault();
        e.stopPropagation();
    }

    // --- Sample pane ---

    function entries() {
        return Array.prototype.filter.call(
            document.querySelectorAll('#file-nav .browser-entry'),
            function(el) { return el.offsetParent !== null; });
    }

    function nameOf(el) {
        var n = el.querySelector('.entry-name');
        return (n ? n.textContent : el.textContent).trim();
    }

    // highlight makes el the list's one Tab stop and focuses it.
    function highlight(el) {
        if (!el) return;
        document.querySelectorAll('#file-nav .browser-entry').forEach(function(x) {
            x.setAttribute('tabindex', x === el ? '0' : '-1');
        });
        el.focus();
        el.scrollIntoView({ block: 'nearest' });
    }

    // refreshList gives the list one Tab stop and applies a pending focus.
    function refreshList() {
        var all = document.querySelectorAll('#file-nav .browser-entry');
        if (!all.length) return;
        var list = entries();
        var current = null;
        all.forEach(function(x) { if (x.getAttribute('tabindex') === '0') current = x; });
        if (pendingFocus) {
            var want = pendingFocus;
            pendingFocus = null;
            var target = list[0];
            if (want.dir) {
                list.forEach(function(x) {
                    if (x.classList.contains('is-dir') && nameOf(x) === want.dir) target = x;
                });
            }
            highlight(target);
            return;
        }
        if (!current || current.offsetParent === null) current = list[0] || all[0];
        all.forEach(function(x) { x.setAttribute('tabindex', x === current ? '0' : '-1'); });
    }

    function upOneFolder() {
        var crumbs = document.querySelectorAll('#file-nav .breadcrumb-link');
        if (crumbs.length < 2) return; // at the top, or search results
        pendingFocus = { dir: crumbs[crumbs.length - 1].textContent.trim() };
        crumbs[crumbs.length - 2].click();
    }

    function onListKey(e, entry) {
        var list = entries();
        var i = list.indexOf(entry);
        switch (e.key) {
        case 'ArrowDown': stop(e); highlight(list[Math.min(i + 1, list.length - 1)]); return;
        case 'ArrowUp': stop(e); highlight(list[Math.max(i - 1, 0)]); return;
        case 'Home': stop(e); highlight(list[0]); return;
        case 'End': stop(e); highlight(list[list.length - 1]); return;
        case 'Enter':
            stop(e);
            if (entry.classList.contains('is-dir')) pendingFocus = 'first';
            entry.click();
            // A pad hit on the MPC armed a pad: Enter on a WAV also loads it there.
            if (typeof MpcLink !== 'undefined' && !entry.classList.contains('is-dir') &&
                /\.wav$/i.test(entry.dataset.path || '')) MpcLink.loadArmed(entry.dataset.path);
            return;
        case 'ArrowRight':
            stop(e);
            if (entry.classList.contains('is-dir')) {
                pendingFocus = 'first';
                entry.click();
            }
            return;
        case 'ArrowLeft': stop(e); upOneFolder(); return;
        case ' ': {
            stop(e);
            var play = entry.querySelector('.entry-preview-btn');
            if (play) play.click();
            return;
        }
        }
    }

    // --- Pad grid ---

    // neighbour returns the pad nearest to pad in direction key, by position.
    function neighbour(pad, key) {
        var grid = pad.closest('.pad-grid');
        if (!grid) return null;
        var a = pad.getBoundingClientRect();
        var best = null, bestDist = Infinity;
        grid.querySelectorAll('.pad-btn').forEach(function(p) {
            if (p === pad) return;
            var b = p.getBoundingClientRect();
            var dx = b.left - a.left, dy = b.top - a.top;
            var ok = key === 'ArrowRight' ? dx > 2 && Math.abs(dy) < a.height / 2
                : key === 'ArrowLeft' ? dx < -2 && Math.abs(dy) < a.height / 2
                : key === 'ArrowDown' ? dy > 2 && Math.abs(dx) < a.width / 2
                : dy < -2 && Math.abs(dx) < a.width / 2;
            var dist = Math.abs(dx) + Math.abs(dy);
            if (ok && dist < bestDist) { best = p; bestDist = dist; }
        });
        return best;
    }

    // selectPad selects a pad like a click does, but without playing it.
    function selectPad(p) {
        document.querySelectorAll('.pad-btn.selected').forEach(function(b) { b.classList.remove('selected'); });
        p.classList.add('selected');
        var url = p.getAttribute('hx-get');
        if (url && document.getElementById('pad-params') && typeof htmx !== 'undefined') {
            htmx.ajax('GET', url, { target: '#pad-params', indicator: '#pad-section-loading' });
        }
    }

    // --- Bank buttons and tabs ---

    function sideways(el, selector, key) {
        var all = Array.prototype.slice.call(el.parentElement.querySelectorAll(selector));
        var i = all.indexOf(el) + (key === 'ArrowRight' ? 1 : -1);
        return all[i] || null;
    }

    document.addEventListener('keydown', function(e) {
        if (typing(e.target) || e.altKey || e.ctrlKey || e.metaKey) return;
        var t = e.target;
        if (!t || !t.closest) return;

        var entry = t.closest('#file-nav .browser-entry');
        if (entry && t === entry) { onListKey(e, entry); return; }

        // Keys 1-4 on a pad: the layer that keyboard loads go to (MpcLink).
        if (/^[1-4]$/.test(e.key) && t.closest('.pad-btn') && typeof MpcLink !== 'undefined') {
            stop(e);
            MpcLink.setLayer(parseInt(e.key, 10));
            return;
        }

        var arrow = e.key === 'ArrowLeft' || e.key === 'ArrowRight' ||
            e.key === 'ArrowUp' || e.key === 'ArrowDown';
        if (!arrow) {
            var tab = t.closest('#detail-tabs .detail-tab');
            if (tab && t === tab && e.key === 'Enter') { stop(e); tab.click(); }
            return;
        }

        var pad = t.closest('.pad-btn');
        if (pad) {
            stop(e);
            var next = neighbour(pad, e.key);
            if (next) { next.focus(); selectPad(next); }
            return;
        }
        if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
        var bank = t.closest('.bank-tab, .wav-bank-btn');
        if (bank) {
            stop(e);
            var nb = sideways(bank, bank.classList.contains('bank-tab') ? '.bank-tab' : '.wav-bank-btn', e.key);
            if (nb) { nb.focus(); nb.click(); }
            return;
        }
        var dtab = t.closest('#detail-tabs .detail-tab');
        if (dtab && t === dtab) {
            stop(e);
            var nt = sideways(dtab, '.detail-tab', e.key);
            if (nt) { nt.click(); nt.focus(); }
        }
    }, true);

    document.addEventListener('DOMContentLoaded', refreshList);
    document.addEventListener('htmx:afterSettle', refreshList);
    // Folding a group (BrowseGroups) can hide the entry that holds the Tab stop.
    document.addEventListener('click', function(e) {
        if (e.target.closest && e.target.closest('#file-nav .nav-divider')) setTimeout(refreshList, 0);
    });

    return { refreshList: refreshList, selectPad: selectPad };
})();
