package buttons

import (
	"bytes"
	"strings"
	"testing"
)

func notes(t *testing.T, ps []Press) []byte {
	t.Helper()
	var out []byte
	for _, p := range ps {
		out = append(out, p.Note)
	}
	return out
}

func TestParseBasic(t *testing.T) {
	ps, err := Parse("MAIN, F3, cursor down x2, 90, enter", false)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{77, 95, 11, 11, 110, 101, 113}
	if got := notes(t, ps); !bytes.Equal(got, want) {
		t.Fatalf("notes = %v, want %v", got, want)
	}
	if ps[2].Name != "CURSOR DOWN" || ps[4].Name != "9" {
		t.Fatalf("names = %q, %q", ps[2].Name, ps[4].Name)
	}
}

func TestParseAliasesAndSeparators(t *testing.T) {
	ps, err := Parse("up;  Dub\nPLAY START, <<bar, track select 3, data plus, −, Bank C, ×2", false)
	if err == nil {
		t.Fatalf("a bare repeat must be refused, got %v", ps)
	}
	ps, err = Parse("up;  Dub\nPLAY START, <<bar, track select 3, data plus, −, Bank C, F6 ×2, track 16", false)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{10, 4, 1, 7, 31, 114, 112, 91, 98, 98, 44}
	if got := notes(t, ps); !bytes.Equal(got, want) {
		t.Fatalf("notes = %v, want %v", got, want)
	}
}

func TestParseFromMain(t *testing.T) {
	for _, keys := range []string{"STOP", "main, stop"} {
		ps, err := Parse(keys, true)
		if err != nil {
			t.Fatal(err)
		}
		if got := notes(t, ps); !bytes.Equal(got, []byte{77, 3}) {
			t.Fatalf("%q: notes = %v, want [77 3]", keys, got)
		}
	}
}

func TestParseRecordAmbiguous(t *testing.T) {
	_, err := Parse("record", false)
	if err == nil || !strings.Contains(err.Error(), "REC") || !strings.Contains(err.Error(), "RECORD MODE") {
		t.Fatalf("err = %v", err)
	}
	ps, err := Parse("rec, record mode", false)
	if err != nil || !bytes.Equal(notes(t, ps), []byte{5, 18}) {
		t.Fatalf("ps = %v, err = %v", ps, err)
	}
}

func TestParseUnknownKey(t *testing.T) {
	_, err := Parse("MAIN, CURSOR DWN", false)
	if err == nil || !strings.Contains(err.Error(), "CURSOR DWN") {
		t.Fatalf("err = %v", err)
	}
	for _, bad := range []string{"TRACK 17", "F7", "BANK E", "CURSOR DOWN x0"} {
		if _, err := Parse(bad, false); err == nil {
			t.Fatalf("%q: no error", bad)
		}
	}
}

func TestParseTooMany(t *testing.T) {
	_, err := Parse("CURSOR DOWN x100", false)
	if err == nil || !strings.Contains(err.Error(), "64") {
		t.Fatalf("err = %v", err)
	}
	if _, err := Parse("CURSOR DOWN x63", true); err != nil {
		t.Fatalf("64 presses with MAIN must pass: %v", err)
	}
	if _, err := Parse("CURSOR DOWN x64", true); err == nil {
		t.Fatal("65 presses with MAIN must fail")
	}
}

func TestParseEmpty(t *testing.T) {
	for _, keys := range []string{"", "  ", ", ;"} {
		if _, err := Parse(keys, true); err == nil {
			t.Fatalf("%q: no error", keys)
		}
	}
}

func TestPressMessages(t *testing.T) {
	p := Press{Name: "STOP", Note: 3}
	if !bytes.Equal(p.On(), []byte{0x9F, 3, 100}) || !bytes.Equal(p.Off(), []byte{0x8F, 3, 0}) {
		t.Fatalf("on %v off %v", p.On(), p.Off())
	}
}

func TestListUniqueNotes(t *testing.T) {
	seen := map[byte]string{}
	var main, looper bool
	for _, p := range List() {
		if other, ok := seen[p.Note]; ok {
			t.Fatalf("note %d used by %s and %s", p.Note, other, p.Name)
		}
		seen[p.Note] = p.Name
		main = main || (p.Name == "MAIN" && p.Note == 77)
		looper = looper || (p.Name == "LOOPER" && p.Note == 116)
	}
	if !main || !looper {
		t.Fatal("MAIN 77 or LOOPER 116 missing")
	}
	if len(seen) != 75 {
		t.Fatalf("%d buttons, want 75", len(seen))
	}
}
