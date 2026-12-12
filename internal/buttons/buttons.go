// Package buttons turns a list of MPC 1000 button names into the MIDI notes
// that press those buttons through JJOS's "Midi Note/CC To Button" map.
//
// The note table is the map in JJ's MPC Controller settings file
// (MPC1K_SETUPS.SYS), loaded on the MPC with its channel set to 16.
package buttons

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Channel is the MIDI channel the MPC's button map listens on (1-16).
const Channel = 16

// MaxPresses is the most presses one key list may hold, MAIN included.
const MaxPresses = 64

// Press is one button press: the button's name and its note.
type Press struct {
	Name string
	Note byte
}

// On is the note-on message for the press (velocity 100, channel 16).
func (p Press) On() []byte { return []byte{0x90 | (Channel - 1), p.Note, 100} }

// Off is the note-off message for the press.
func (p Press) Off() []byte { return []byte{0x80 | (Channel - 1), p.Note, 0} }

// table is every button, in note order.
var table = buildTable()

func buildTable() []Press {
	t := []Press{
		{"START", 1}, {"PLAY", 2}, {"STOP", 3}, {"OVER DUB", 4}, {"REC", 5},
		{"NEXT BAR", 6}, {"PREV BAR", 7}, {"NEXT STEP", 8}, {"PREV STEP", 9},
		{"CURSOR UP", 10}, {"CURSOR DOWN", 11}, {"CURSOR RIGHT", 12}, {"CURSOR LEFT", 13},
		{"SLIDER", 14}, {"LOAD", 15}, {"SAVE", 16}, {"TRACK MIXER", 17}, {"RECORD MODE", 18},
		{"TRIM", 19}, {"PROGRAM", 20}, {"PAD MIXER", 21},
		{"OTHER", 23}, {"EFFECT", 24}, {"SEQ EDIT", 25}, {"STEP EDIT", 26}, {"GRID", 27}, {"SONG", 28},
	}
	for i := 1; i <= 16; i++ {
		t = append(t, Press{fmt.Sprintf("TRACK %d", i), byte(28 + i)})
	}
	t = append(t, Press{"MAIN", 77}, Press{"WINDOW", 78},
		Press{"FULL LEVEL", 85}, Press{"16 LEVELS", 86}, Press{"NEXT SEQ", 87}, Press{"TRACK MUTE", 88},
		Press{"BANK A", 89}, Press{"BANK B", 90}, Press{"BANK C", 91}, Press{"BANK D", 92})
	for i := 1; i <= 6; i++ {
		t = append(t, Press{fmt.Sprintf("F%d", i), byte(92 + i)})
	}
	for i := 0; i <= 9; i++ {
		t = append(t, Press{strconv.Itoa(i), byte(101 + i)})
	}
	return append(t, Press{"+", 111}, Press{"-", 112}, Press{"ENTER", 113},
		Press{"DATA +", 114}, Press{"DATA -", 115}, Press{"LOOPER", 116})
}

// aliases are other names for buttons, after normalize.
var aliases = map[string]string{
	"UP": "CURSOR UP", "DOWN": "CURSOR DOWN", "RIGHT": "CURSOR RIGHT", "LEFT": "CURSOR LEFT",
	"DUB": "OVER DUB", "OVERDUB": "OVER DUB", "PLAY START": "START",
	"BAR>>": "NEXT BAR", "<<BAR": "PREV BAR", "STEP>>": "NEXT STEP", "<<STEP": "PREV STEP",
	"DATA PLUS": "DATA +", "DATA MINUS": "DATA -", "PLUS": "+", "MINUS": "-",
	"NUMERIC +": "+", "NUMERIC -": "-", "NUMERIC ENTER": "ENTER",
	"16 LEVEL": "16 LEVELS", "LOOPING REC": "LOOPER",
}

var byName = func() map[string]Press {
	m := map[string]Press{}
	for _, p := range table {
		m[p.Name] = p
	}
	return m
}()

// List returns every button, in note order.
func List() []Press { return append([]Press(nil), table...) }

// normalize upper-cases a key, turns "−" into "-" and squeezes spaces.
func normalize(s string) string {
	s = strings.ReplaceAll(strings.ToUpper(s), "−", "-")
	return strings.Join(strings.Fields(s), " ")
}

// splitRepeat splits "CURSOR DOWN X3" into "CURSOR DOWN" and 3.
func splitRepeat(key string) (string, int, error) {
	f := strings.Fields(key)
	last := f[len(f)-1]
	for _, x := range []string{"X", "×"} {
		if n, ok := strings.CutPrefix(last, x); ok && n != "" {
			count, err := strconv.Atoi(n)
			if err != nil {
				return key, 1, nil // not a repeat, e.g. a name ending in X
			}
			if len(f) == 1 {
				return "", 0, fmt.Errorf("%q repeats nothing; write the button name before it, for example \"CURSOR DOWN x3\"", last)
			}
			if count < 1 {
				return "", 0, fmt.Errorf("%q: the repeat count must be 1 or more", key)
			}
			return strings.Join(f[:len(f)-1], " "), count, nil
		}
	}
	return key, 1, nil
}

func lookup(name string) ([]Press, error) {
	if name == "RECORD" {
		return nil, errors.New(`"RECORD" is not clear: say REC for the record button, or RECORD MODE for the Record screen`)
	}
	if a, ok := aliases[name]; ok {
		name = a
	}
	if p, ok := byName[name]; ok {
		return []Press{p}, nil
	}
	if strings.TrimRight(name, "0123456789") == "" { // a number: one press per digit
		var out []Press
		for _, d := range name {
			out = append(out, byName[string(d)])
		}
		return out, nil
	}
	if rest, ok := strings.CutPrefix(name, "TRACK SELECT "); ok {
		if p, ok := byName["TRACK "+rest]; ok {
			return []Press{p}, nil
		}
	}
	return nil, fmt.Errorf("%q is not an MPC button name. Use list_buttons to see the names", name)
}

// Parse turns a key list into presses. Keys are separated by commas,
// semicolons or new lines; case and extra spaces do not matter. "x3" after a
// name repeats it; a number such as "90" is one press per digit. With
// fromMain, MAIN is pressed first unless the list already starts with MAIN.
// Nothing is returned if any key is wrong.
func Parse(keys string, fromMain bool) ([]Press, error) {
	var out []Press
	for _, raw := range strings.FieldsFunc(keys, func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == '\r' }) {
		key := normalize(raw)
		if key == "" {
			continue
		}
		name, count, err := splitRepeat(key)
		if err != nil {
			return nil, err
		}
		ps, err := lookup(name)
		if err != nil {
			return nil, err
		}
		for range count {
			out = append(out, ps...)
			if len(out) > MaxPresses {
				return nil, fmt.Errorf("Too many presses: at most %d in one list. Split the work into smaller lists.", MaxPresses)
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("No buttons given. Give one or more button names, separated by commas.")
	}
	if fromMain && out[0].Name != "MAIN" {
		out = append([]Press{byName["MAIN"]}, out...)
		if len(out) > MaxPresses {
			return nil, fmt.Errorf("Too many presses: at most %d in one list, MAIN included. Split the work into smaller lists.", MaxPresses)
		}
	}
	return out, nil
}
