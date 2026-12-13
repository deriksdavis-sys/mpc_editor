package midilink

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maxgarvey/mpc_editor/internal/seq"
)

func TestRecentKeepsNoteOnsNewestFirst(t *testing.T) {
	r := NewRecent(32)
	t0 := time.Unix(1000, 0)
	r.Feed([]byte{0x90, 36, 100}, t0)                   // note-on ch 1
	r.Feed([]byte{0x80, 36, 0}, t0.Add(time.Second))    // note-off: ignored
	r.Feed([]byte{0x90, 38, 0}, t0.Add(2*time.Second))  // note-on vel 0 = off: ignored
	r.Feed([]byte{0x99, 40, 90}, t0.Add(3*time.Second)) // note-on ch 10

	got := r.Last(5)
	if len(got) != 2 {
		t.Fatalf("Last(5) = %+v, want 2 hits", got)
	}
	if got[0].Note != 40 || got[0].Channel != 10 || got[0].Velocity != 90 {
		t.Errorf("newest = %+v, want note 40 ch 10 vel 90", got[0])
	}
	if got[1].Note != 36 || got[1].Channel != 1 || !got[1].At.Equal(t0) {
		t.Errorf("older = %+v, want note 36 ch 1 at t0", got[1])
	}
}

func TestRecentCapacity(t *testing.T) {
	r := NewRecent(32)
	for i := range 40 {
		r.Feed([]byte{0x90, byte(i), 100}, time.Unix(int64(i), 0))
	}
	got := r.Last(100)
	if len(got) != 32 {
		t.Fatalf("kept %d hits, want 32", len(got))
	}
	if got[0].Note != 39 || got[31].Note != 8 {
		t.Errorf("kept notes %d..%d, want 39..8", got[0].Note, got[31].Note)
	}
}

func oneNoteSeq() *seq.Sequence {
	s := &seq.Sequence{BPM: 120, Bars: 1}
	s.Tracks[0] = seq.Track{Index: 0, Name: "Drums", MIDIChannel: 0}
	s.Events = []seq.Event{{Tick: 96, Track: 0, Type: seq.EventNoteOn, Note: 36, Velocity: 100, Duration: 48}}
	return s
}

func TestScheduleTimesAndChannels(t *testing.T) {
	got := Schedule(oneNoteSeq(), 10)
	if len(got) != 2 {
		t.Fatalf("Schedule = %+v, want note-on and note-off", got)
	}
	if got[0].At != 500*time.Millisecond || !bytes.Equal(got[0].Msg, []byte{0x99, 36, 100}) {
		t.Errorf("first = %v % x, want 500ms 99 24 64", got[0].At, got[0].Msg)
	}
	if got[1].At != 750*time.Millisecond || !bytes.Equal(got[1].Msg, []byte{0x89, 36, 0}) {
		t.Errorf("second = %v % x, want 750ms 89 24 00", got[1].At, got[1].Msg)
	}
}

func TestScheduleNoteOffFirstAtSameTime(t *testing.T) {
	s := oneNoteSeq()
	s.Tracks[1] = seq.Track{Index: 1, MIDIChannel: 2}
	// Second note starts exactly when the first ends (tick 144).
	s.Events = append(s.Events, seq.Event{Tick: 144, Track: 1, Type: seq.EventNoteOn, Note: 40, Velocity: 80, Duration: 10})
	got := Schedule(s, 10)
	if len(got) != 4 {
		t.Fatalf("got %d messages, want 4", len(got))
	}
	if got[1].At != got[2].At || got[1].Msg[0]&0xF0 != 0x80 || got[2].Msg[0] != 0x91 {
		t.Errorf("at 750ms want note-off then note-on ch 2, got % x then % x", got[1].Msg, got[2].Msg)
	}
}

type fakeOut struct {
	mu   sync.Mutex
	msgs [][]byte
}

func (f *fakeOut) Send(msg []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.msgs = append(f.msgs, append([]byte(nil), msg...))
	return nil
}
func (f *fakeOut) Close() error { return nil }

func (f *fakeOut) all() [][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]byte(nil), f.msgs...)
}

func TestPlayerStopSendsAllNotesOff(t *testing.T) {
	out := &fakeOut{}
	p := NewPlayer(out)
	if err := p.Play(oneNoteSeq(), 10); err != nil {
		t.Fatal(err)
	}
	if !p.Status().Playing {
		t.Error("Status().Playing = false right after Play")
	}
	p.Stop()
	if p.Status().Playing {
		t.Error("Status().Playing = true after Stop")
	}
	found := false
	for _, m := range out.all() {
		if bytes.Equal(m, []byte{0xB9, 123, 0}) {
			found = true
		}
	}
	if !found {
		t.Errorf("no all-notes-off [b9 7b 00] after Stop; sent % x", out.all())
	}
}

func TestPlayerPlaysToTheEnd(t *testing.T) {
	out := &fakeOut{}
	p := NewPlayer(out)
	s := oneNoteSeq()
	s.BPM = 960 // 96 ticks = 62.5 ms, so the test is quick
	if err := p.Play(s, 10); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for p.Status().Playing && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if p.Status().Playing {
		t.Fatal("still playing after 2 s")
	}
	msgs := out.all()
	if len(msgs) < 2 || !bytes.Equal(msgs[0], []byte{0x99, 36, 100}) || !bytes.Equal(msgs[1], []byte{0x89, 36, 0}) {
		t.Errorf("sent % x, want note-on then note-off", msgs)
	}
}

// Two Play calls at the same time (a double-click, or Claude and the page
// together) must not leave a playback that Stop cannot reach.
func TestPlayerConcurrentPlayThenStopSilences(t *testing.T) {
	out := &fakeOut{}
	p := NewPlayer(out)
	s := &seq.Sequence{BPM: 960, Bars: 4}
	s.Tracks[0] = seq.Track{Index: 0, MIDIChannel: 0}
	for i := range 64 { // one note every 24 ticks (15.6 ms at 960 BPM): about 1 s in all
		s.Events = append(s.Events, seq.Event{Tick: uint32(i * 24), Track: 0, Type: seq.EventNoteOn,
			Note: 36, Velocity: 100, Duration: 6})
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = p.Play(s, 10)
		}()
	}
	wg.Wait()
	p.Stop()
	after := len(out.all())
	time.Sleep(300 * time.Millisecond)
	for _, m := range out.all()[after:] {
		if m[0]&0xF0 == 0x90 {
			t.Fatalf("note-on % x arrived after Stop: a playback was left running", m)
		}
	}
	if p.Status().Playing {
		t.Error("Status().Playing = true after Stop")
	}
}

// Channel 16 belongs to the MPC's button map: music on it would press buttons.
func TestPlayerRefusesButtonChannel(t *testing.T) {
	trackOn16 := oneNoteSeq()
	trackOn16.Tracks[0].MIDIChannel = 16
	trackOn20 := oneNoteSeq() // 17-32 (MIDI out B) are clamped to 16
	trackOn20.Tracks[0].MIDIChannel = 20
	for name, c := range map[string]struct {
		s  *seq.Sequence
		ch int
	}{"default 16": {oneNoteSeq(), 16}, "track 16": {trackOn16, 1}, "track 20": {trackOn20, 1}} {
		out := &fakeOut{}
		err := NewPlayer(out).Play(c.s, c.ch)
		if err == nil || !strings.Contains(err.Error(), "16") {
			t.Errorf("%s: err = %v, want a channel 16 refusal", name, err)
		}
		if len(out.all()) != 0 {
			t.Errorf("%s: sent % x", name, out.all())
		}
	}
}

func TestRecentSubscribeGetsEachNewHit(t *testing.T) {
	r := NewRecent(4)
	ch, cancel := r.Subscribe()
	r.Feed([]byte{0x90, 40, 99}, time.Now())
	r.Feed([]byte{0x80, 40, 0}, time.Now()) // note-off: not a hit
	select {
	case h := <-ch:
		if h.Note != 40 || h.Velocity != 99 || h.Channel != 1 {
			t.Fatalf("hit = %+v", h)
		}
	case <-time.After(time.Second):
		t.Fatal("no hit")
	}
	if got := r.Last(1); len(got) != 1 || got[0].Note != 40 {
		t.Fatalf("Last still has the hit for Claude: %+v", got)
	}
	cancel()
	r.Feed([]byte{0x90, 41, 99}, time.Now()) // after cancel: must not block or panic
	select {
	case h, ok := <-ch:
		if ok {
			t.Fatalf("hit after cancel: %+v", h)
		}
	default:
	}
}

func TestRecentFeedNeverBlocksOnASlowSubscriber(t *testing.T) {
	r := NewRecent(4)
	_, cancel := r.Subscribe()
	defer cancel()
	done := make(chan struct{})
	go func() {
		for i := 0; i < 1000; i++ {
			r.Feed([]byte{0x90, 40, 99}, time.Now())
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Feed blocked")
	}
}
