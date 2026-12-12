// MPC Editor - resizable and foldable panes.
//
// Markers in the templates:
//   <div class="pane-split" data-split="NAME" data-min="25" data-max="75">
//       A drag line between two side-by-side panes. Its parent is the grid
//       container; the pane before it gets the width, as CSS --split-NAME (%).
//   <div class="pane-edge" data-resize-height="NAME" data-min="80" data-max="600">
//       A drag edge under the element before it, which gets the height (px).
//       After a change, window gets a "pane-resize" event (detail.target).
//   <div data-fold="NAME"> with an <h3> heading: a fold button goes into the
//       heading; folded hides everything else in the section.
// Sizes and folds are kept in localStorage under "pane:NAME" and
// "pane:fold:NAME". Double-click on a line or edge resets it; arrow keys
// move it (2 % or 20 px).

const Panes = (function() {
    var SPLIT_STEP = 2, HEIGHT_STEP = 20;

    function stored(key, min, max) {
        var v = parseFloat(localStorage.getItem(key));
        return (v >= min && v <= max) ? v : null;
    }

    // later runs fn on the next frame. Measuring the layout at once while
    // setting a stored size would start the pane's CSS transition from the
    // default size, so the page would open with the pane still moving.
    function later(fn) { requestAnimationFrame(fn); }

    function clamp(v, min, max) { return Math.min(max, Math.max(min, v)); }

    function prepare(handle, orientation, min, max) {
        handle.setAttribute('role', 'separator');
        handle.setAttribute('aria-orientation', orientation);
        handle.setAttribute('aria-valuemin', String(min));
        handle.setAttribute('aria-valuemax', String(max));
        handle.setAttribute('tabindex', '0');
        if (!handle.title) handle.title = 'Drag to resize. Double-click to reset.';
    }

    // Shared drag wiring: onMove(e) during the drag, onDone() at the end.
    function onDrag(handle, onStart, onMove, onDone) {
        handle.addEventListener('mousedown', function(e) {
            if (e.button !== 0) return;
            e.preventDefault();
            onStart(e);
            document.body.classList.add('pane-resizing');
            handle.classList.add('dragging');
            function up() {
                document.removeEventListener('mousemove', onMove);
                document.removeEventListener('mouseup', up);
                document.body.classList.remove('pane-resizing');
                handle.classList.remove('dragging');
                onDone();
            }
            document.addEventListener('mousemove', onMove);
            document.addEventListener('mouseup', up);
        });
    }

    // split wires a vertical drag line. o: {container, first, cssVar, key, min, max}.
    function split(handle, o) {
        prepare(handle, 'vertical', o.min, o.max);
        function share() {
            return o.first.getBoundingClientRect().width / o.container.getBoundingClientRect().width * 100;
        }
        function set(pct) {
            if (pct === null) o.container.style.removeProperty(o.cssVar);
            else o.container.style.setProperty(o.cssVar, pct + '%');
            later(function() { handle.setAttribute('aria-valuenow', String(Math.round(share()))); });
        }
        function save(pct) { localStorage.setItem(o.key, pct.toFixed(2)); }
        set(stored(o.key, o.min, o.max));

        var grab = 0, pct = null;
        onDrag(handle, function(e) {
            // Keep the point grabbed under the mouse: measure from the pane's edge.
            grab = e.clientX - o.first.getBoundingClientRect().right;
            pct = null;
        }, function(e) {
            var box = o.container.getBoundingClientRect();
            pct = clamp((e.clientX - grab - box.left) / box.width * 100, o.min, o.max);
            set(pct);
        }, function() {
            if (pct !== null) save(pct);
        });
        handle.addEventListener('dblclick', function() {
            localStorage.removeItem(o.key);
            set(null);
        });
        handle.addEventListener('keydown', function(e) {
            var d = e.key === 'ArrowRight' ? SPLIT_STEP : e.key === 'ArrowLeft' ? -SPLIT_STEP : 0;
            if (!d) return;
            e.preventDefault();
            var p = clamp(share() + d, o.min, o.max);
            set(p);
            save(p);
        });
    }

    // height wires a bottom drag edge. o: {target, key, min, max}.
    function height(edge, o) {
        prepare(edge, 'horizontal', o.min, o.max);
        function now() { return o.target.getBoundingClientRect().height; }
        function set(px) {
            o.target.style.height = px === null ? '' : px + 'px';
            later(function() { edge.setAttribute('aria-valuenow', String(Math.round(now()))); });
            window.dispatchEvent(new CustomEvent('pane-resize', { detail: { target: o.target } }));
        }
        function save(px) { localStorage.setItem(o.key, String(Math.round(px))); }
        var start = stored(o.key, o.min, o.max);
        if (start !== null) set(start);
        else later(function() { edge.setAttribute('aria-valuenow', String(Math.round(now()))); });

        var y0 = 0, h0 = 0, px = null;
        onDrag(edge, function(e) {
            y0 = e.clientY;
            h0 = now();
            px = null;
        }, function(e) {
            px = clamp(h0 + e.clientY - y0, o.min, o.max);
            set(px);
        }, function() {
            if (px !== null) save(px);
        });
        edge.addEventListener('dblclick', function() {
            localStorage.removeItem(o.key);
            set(null);
        });
        edge.addEventListener('keydown', function(e) {
            var d = e.key === 'ArrowDown' ? HEIGHT_STEP : e.key === 'ArrowUp' ? -HEIGHT_STEP : 0;
            if (!d) return;
            e.preventDefault();
            var p = clamp(now() + d, o.min, o.max);
            set(p);
            save(p);
        });
    }

    // fold puts a fold button into the section's first <h3>.
    function fold(section, key) {
        var heading = section.querySelector('h3');
        if (!heading) return;
        var name = heading.textContent.trim();
        var btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'fold-btn';
        heading.insertBefore(btn, heading.firstChild);
        function apply(folded) {
            section.classList.toggle('is-folded', folded);
            btn.textContent = folded ? '►' : '▼';
            btn.setAttribute('aria-expanded', folded ? 'false' : 'true');
            btn.setAttribute('aria-label', name);
            btn.title = folded ? 'Open ' + name : 'Fold ' + name;
        }
        apply(localStorage.getItem(key) === '1');
        btn.addEventListener('click', function() {
            var folded = !section.classList.contains('is-folded');
            localStorage.setItem(key, folded ? '1' : '0');
            apply(folded);
        });
    }

    function num(el, attr, def) {
        var v = parseFloat(el.getAttribute(attr));
        return isNaN(v) ? def : v;
    }

    // scan wires every marker under root that is not wired yet.
    function scan(root) {
        root = root || document;
        if (!root.querySelectorAll) return;
        root.querySelectorAll('[data-split]:not([data-panes-ready])').forEach(function(h) {
            h.setAttribute('data-panes-ready', '');
            var name = h.getAttribute('data-split');
            if (!h.previousElementSibling) return;
            split(h, {
                container: h.parentElement,
                first: h.previousElementSibling,
                cssVar: '--split-' + name,
                key: 'pane:' + name,
                min: num(h, 'data-min', 15),
                max: num(h, 'data-max', 85)
            });
        });
        root.querySelectorAll('[data-resize-height]:not([data-panes-ready])').forEach(function(e) {
            e.setAttribute('data-panes-ready', '');
            if (!e.previousElementSibling) return;
            height(e, {
                target: e.previousElementSibling,
                key: 'pane:' + e.getAttribute('data-resize-height'),
                min: num(e, 'data-min', 80),
                max: num(e, 'data-max', 600)
            });
        });
        root.querySelectorAll('[data-fold]:not([data-panes-ready])').forEach(function(s) {
            s.setAttribute('data-panes-ready', '');
            fold(s, 'pane:fold:' + s.getAttribute('data-fold'));
        });
    }

    document.addEventListener('DOMContentLoaded', function() { scan(document); });
    document.addEventListener('htmx:afterSettle', function() { scan(document); });

    return { scan: scan, split: split, height: height, fold: fold };
})();
