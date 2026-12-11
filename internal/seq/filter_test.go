package seq

import "testing"

func filterFixture() *Sequence {
	s := &Sequence{BPM: 120, Bars: 1}
	s.Tracks[0] = Track{Index: 0, Name: "Drums", MIDIChannel: 1}
	s.Tracks[1] = Track{Index: 1, Name: "Bass", MIDIChannel: 2}
	s.Tracks[2] = Track{Index: 2, Name: "Empty", MIDIChannel: 3}
	s.Events = []Event{
		{Tick: 0, Track: 0, Type: EventNoteOn, Note: 36, Velocity: 100, Duration: 10},
		{Tick: 24, Track: 1, Type: EventNoteOn, Note: 40, Velocity: 90, Duration: 10},
		{Tick: 48, Track: 0, Type: EventNoteOn, Note: 38, Velocity: 80, Duration: 10},
		{Tick: 72, Track: 1, Type: EventNoteOn, Note: 41, Velocity: 70, Duration: 10},
		// Track 2 has only a non-note event: it must not count as a track with notes.
		{Tick: 0, Track: 2, Type: EventProgramChange, Note: 5},
	}
	return s
}

func TestFilterTrackKeepsOnlyTrack(t *testing.T) {
	s := filterFixture()
	before := len(s.Events)

	got := FilterTrack(s, 1)

	if got == s {
		t.Fatal("FilterTrack(s, 1) returned the original sequence, want a copy")
	}
	if len(got.Events) != 2 {
		t.Fatalf("len(Events) = %d, want 2", len(got.Events))
	}
	for _, ev := range got.Events {
		if ev.Track != 1 {
			t.Errorf("event on track %d, want only track 1", ev.Track)
		}
	}
	if got.Events[0].Tick != 24 || got.Events[1].Tick != 72 {
		t.Errorf("ticks = %d, %d; want 24, 72 (order kept)", got.Events[0].Tick, got.Events[1].Tick)
	}
	if got.BPM != s.BPM || got.Bars != s.Bars || got.Tracks[1].Name != "Bass" {
		t.Error("copy lost sequence metadata")
	}
	if len(s.Events) != before || s.Events[1].Track != 1 || s.Events[2].Track != 0 {
		t.Error("FilterTrack modified the original sequence")
	}
}

func TestFilterTrackAll(t *testing.T) {
	s := filterFixture()
	if got := FilterTrack(s, -1); got != s {
		t.Error("FilterTrack(s, -1) must return the same pointer")
	}
}

func TestTracksWithNotes(t *testing.T) {
	got := TracksWithNotes(filterFixture())
	if len(got) != 2 {
		t.Fatalf("got %d tracks, want 2 (tracks 0 and 1)", len(got))
	}
	if got[0].Index != 0 || got[1].Index != 1 {
		t.Errorf("indexes = %d, %d; want 0, 1", got[0].Index, got[1].Index)
	}
	if got[0].Name != "Drums" {
		t.Errorf("name = %q, want Drums", got[0].Name)
	}
}
