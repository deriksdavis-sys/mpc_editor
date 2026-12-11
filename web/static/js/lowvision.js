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
