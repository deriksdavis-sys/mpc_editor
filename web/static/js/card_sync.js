// CardSync — Get from MPC / Send to MPC buttons and their progress panel.
// The server runs the job (USB mode by button presses, copy, eject, MAIN);
// this file starts it, polls /api/mpc/job, and shows the steps in large text.
var CardSync = (function () {
    var POLL_MS = 400;
    var timer = null;
    var kind = '';
    var lastSeq = '';

    function el(id) { return document.getElementById(id); }

    // The panel is built on first use, so every page that loads this file
    // gets it without template changes.
    function panel() {
        var p = el('card-panel');
        if (p) return p;
        p = document.createElement('div');
        p.id = 'card-panel';
        p.className = 'card-panel';
        p.setAttribute('role', 'status');
        p.setAttribute('aria-live', 'polite');
        p.hidden = true;
        p.innerHTML =
            '<h2 id="card-title" class="card-title"></h2>' +
            '<ul id="card-steps" class="card-steps"></ul>' +
            '<div id="card-conflicts" class="card-question" hidden>' +
            '  <p>These files were changed on the MPC since the last sync. Replace these on the card?</p>' +
            '  <ul id="card-conflict-list"></ul>' +
            '  <button type="button" id="card-replace-btn" class="btn-primary">Replace these</button>' +
            '  <button type="button" id="card-cancel-btn">Cancel</button>' +
            '</div>' +
            '<div id="card-choices" class="card-question" hidden>' +
            '  <p>A track names a program that is in more than one folder. Choose one for each:</p>' +
            '  <div id="card-choice-list"></div>' +
            '  <button type="button" id="card-choice-send-btn" class="btn-primary">Send</button>' +
            '</div>' +
            '<p id="card-summary" class="card-summary"></p>' +
            '<p id="card-error" class="card-error"></p>' +
            '<button type="button" id="card-close-btn">Close</button>';
        document.body.appendChild(p);
        el('card-replace-btn').addEventListener('click', function () { answer(true); });
        el('card-cancel-btn').addEventListener('click', function () { answer(false); });
        el('card-choice-send-btn').addEventListener('click', sendWithChoices);
        el('card-close-btn').addEventListener('click', close);
        return p;
    }

    function open(title) {
        var p = panel();
        el('card-title').textContent = title;
        el('card-steps').innerHTML = '';
        el('card-summary').textContent = '';
        el('card-error').textContent = '';
        el('card-conflicts').hidden = true;
        el('card-choices').hidden = true;
        el('card-close-btn').disabled = true;
        p.hidden = false;
        setBusy(true);
    }

    function setBusy(busy) {
        ['card-get-btn', 'card-send-btn', 'seq-card-send'].forEach(function (id) {
            var b = el(id);
            if (b) b.disabled = busy;
        });
    }

    function fail(msg) {
        el('card-error').textContent = msg;
        el('card-close-btn').disabled = false;
        setBusy(false);
    }

    function post(url, form) {
        return fetch(url, { method: 'POST', body: new URLSearchParams(form || {}) })
            .then(function (r) { return r.json().then(function (j) { return { status: r.status, body: j }; }); });
    }

    function start(url, form, title) {
        open(title);
        post(url, form).then(function (r) {
            if (r.status === 202) { poll(); return; }
            if (r.body.choices) { showChoices(r.body.choices, r.body.error); return; }
            fail(r.body.error || 'The editor did not start the job.');
        }).catch(function () { fail('The MPC Editor did not answer.'); });
    }

    function poll() {
        clearTimeout(timer);
        fetch('/api/mpc/job').then(function (r) { return r.json(); }).then(render)
            .catch(function () { timer = setTimeout(poll, POLL_MS * 3); });
    }

    function render(j) {
        kind = j.kind || kind;
        var ul = el('card-steps');
        ul.innerHTML = '';
        (j.steps || []).forEach(function (s) {
            var li = document.createElement('li');
            li.textContent = s;
            ul.appendChild(li);
        });
        el('card-summary').textContent = j.summary || '';
        if (j.state === 'needs_answer') {
            var list = el('card-conflict-list');
            if (el('card-conflicts').hidden) {
                list.innerHTML = '';
                (j.conflicts || []).forEach(function (c) {
                    var li = document.createElement('li');
                    li.textContent = c;
                    list.appendChild(li);
                });
                el('card-conflicts').hidden = false;
                // The safe answer gets the focus: Enter alone must not replace MPC work.
                el('card-cancel-btn').focus();
            }
            timer = setTimeout(poll, POLL_MS);
            return;
        }
        el('card-conflicts').hidden = true;
        if (j.state === 'running') { timer = setTimeout(poll, POLL_MS); return; }
        if (j.state === 'failed') { fail(j.error || 'The job failed.'); return; }
        el('card-close-btn').disabled = false;
        el('card-close-btn').focus();
        setBusy(false);
    }

    function answer(replace) {
        el('card-conflicts').hidden = true;
        post('/api/mpc/answer', { replace: replace ? 'yes' : 'no' }).then(poll);
    }

    function showChoices(choices, message) {
        var box = el('card-choice-list');
        box.innerHTML = '';
        Object.keys(choices).sort().forEach(function (name) {
            var label = document.createElement('label');
            label.className = 'card-choice';
            label.textContent = name + ' ';
            var sel = document.createElement('select');
            sel.dataset.name = name;
            choices[name].forEach(function (path) {
                var o = document.createElement('option');
                o.value = path;
                o.textContent = path;
                sel.appendChild(o);
            });
            label.appendChild(sel);
            box.appendChild(label);
        });
        el('card-error').textContent = message || '';
        el('card-choices').hidden = false;
        el('card-close-btn').disabled = false;
        setBusy(false);
    }

    function sendWithChoices() {
        var form = { seq: lastSeq };
        el('card-choice-list').querySelectorAll('select').forEach(function (s) {
            form['pick.' + s.dataset.name] = s.value;
        });
        start('/api/mpc/send', form, 'Send to MPC');
    }

    function close() {
        clearTimeout(timer);
        el('card-panel').hidden = true;
        setBusy(false);
        refreshLabel();
        // A Get may add files and reload the open program: show them.
        if (kind === 'get' && el('file-nav')) location.reload();
    }

    function refreshLabel() {
        var label = el('card-send-label');
        if (!label) return;
        fetch('/api/mpc/send-label').then(function (r) { return r.json(); }).then(function (j) {
            label.textContent = j.label || j.error || '';
        }).catch(function () {});
    }

    function init() {
        refreshLabel();
        // A job that runs after a page reload: show it again.
        fetch('/api/mpc/job').then(function (r) { return r.json(); }).then(function (j) {
            if (j.state === 'running' || j.state === 'needs_answer') {
                open(j.kind === 'send' ? 'Send to MPC' : 'Get from MPC');
                render(j);
            }
        }).catch(function () {});
        document.body.addEventListener('htmx:afterSettle', refreshLabel);
    }

    if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
    else init();

    return {
        get: function () { kind = 'get'; start('/api/mpc/get', {}, 'Get from MPC'); },
        send: function (seqPath) {
            kind = 'send';
            lastSeq = seqPath || '';
            start('/api/mpc/send', lastSeq ? { seq: lastSeq } : {}, 'Send to MPC');
        },
        refreshLabel: refreshLabel
    };
})();
