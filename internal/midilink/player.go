package midilink

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/maxgarvey/mpc_editor/internal/buttons"
	"github.com/maxgarvey/mpc_editor/internal/midiport"
	"github.com/maxgarvey/mpc_editor/internal/seq"
	"github.com/maxgarvey/mpc_editor/internal/seqtext"
)

// Timed is one MIDI message at a time from the start of the sequence.
type Timed struct {
	At  time.Duration
	Msg []byte
}

// tickTime converts a tick to time from the start: tick × 60 / (BPM × 96) s.
func tickTime(tick uint32, bpm float64) time.Duration {
	return time.Duration(float64(tick) * 60 * float64(time.Second) / (bpm * seq.PPQN))
}

// channelFor returns the 1–16 channel for a track: the track's MIDI channel
// when it has one, else defaultChannel.
func channelFor(s *seq.Sequence, track, defaultChannel int) int {
	ch := defaultChannel
	if track >= 0 && track < len(s.Tracks) && s.Tracks[track].MIDIChannel > 0 {
		ch = s.Tracks[track].MIDIChannel
	}
	return min(max(ch, 1), 16)
}

// Schedule lists the note-on and note-off messages of the sequence's notes in
// time order. A note-off (0x80|ch, velocity 0) comes at tick + duration; at
// equal times note-offs come before note-ons, so a repeated note sounds again.
func Schedule(s *seq.Sequence, defaultChannel int) []Timed {
	bpm := s.BPM
	if bpm <= 0 {
		bpm = 120
	}
	var out []Timed
	for _, ev := range s.Events {
		if !ev.IsNote() || ev.Velocity == 0 {
			continue
		}
		ch := byte(channelFor(s, ev.Track, defaultChannel) - 1)
		dur := uint32(max(ev.Duration, 1))
		out = append(out,
			Timed{At: tickTime(ev.Tick, bpm), Msg: []byte{0x90 | ch, ev.Note, ev.Velocity}},
			Timed{At: tickTime(ev.Tick+dur, bpm), Msg: []byte{0x80 | ch, ev.Note, 0}},
		)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].At != out[j].At {
			return out[i].At < out[j].At
		}
		return out[i].Msg[0]&0xF0 == 0x80 && out[j].Msg[0]&0xF0 != 0x80
	})
	return out
}

// PlayStatus is what the player is doing now.
type PlayStatus struct {
	Playing bool
	Tick    uint32 // position in ticks, 0 when stopped
	Pos     string // position as "BBB.bb.TT", "" when stopped
}

// Player plays one sequence at a time to a MIDI output.
type Player struct {
	// playMu is held through all of Play and Stop, so two Plays at once
	// (a double-click, or Claude and the page together) cannot both start a
	// playback and leave one that Stop cannot reach.
	playMu   sync.Mutex
	mu       sync.Mutex
	out      midiport.Out
	stop     chan struct{} // closed to stop the running playback
	done     chan struct{} // closed when the playback goroutine ends
	playing  bool
	start    time.Time
	sequence *seq.Sequence
	sounding map[[2]byte]bool // {status channel, note} of notes now on
	channels map[byte]bool    // 0-based channels this playback uses
}

// NewPlayer returns a player that sends to out.
func NewPlayer(out midiport.Out) *Player {
	return &Player{out: out}
}

// Play starts playing s in the background and returns at once. A second
// Play stops the first.
func (p *Player) Play(s *seq.Sequence, defaultChannel int) error {
	if p.out == nil {
		return errors.New("midi: no output port")
	}
	if s == nil {
		return errors.New("midi: no sequence")
	}
	p.playMu.Lock()
	defer p.playMu.Unlock()
	p.stopLocked()

	sched := Schedule(s, defaultChannel)
	channels := map[byte]bool{}
	for _, t := range sched {
		channels[t.Msg[0]&0x0F] = true
	}
	if channels[buttons.Channel-1] {
		return fmt.Errorf("midi: this sequence would play on MIDI channel %d, which is the MPC's button channel: "+
			"its notes would press buttons. Use channel 1-15 for the music (in Settings or the track's MIDI channel)", buttons.Channel)
	}

	p.mu.Lock()
	p.stop = make(chan struct{})
	p.done = make(chan struct{})
	p.playing = true
	p.start = time.Now()
	p.sequence = s
	sounding := map[[2]byte]bool{}
	p.sounding = sounding
	p.channels = channels
	stop, done, start := p.stop, p.done, p.start
	p.mu.Unlock()

	go p.run(sched, start, stop, done, sounding)
	return nil
}

// run sends sched in time. sounding is this playback's own record of notes
// now on (Stop reads it after run has ended).
func (p *Player) run(sched []Timed, start time.Time, stop, done chan struct{}, sounding map[[2]byte]bool) {
	defer close(done)
	timer := time.NewTimer(0)
	defer timer.Stop()
	<-timer.C
	for _, t := range sched {
		if wait := time.Until(start.Add(t.At)); wait > 0 {
			timer.Reset(wait)
			select {
			case <-stop:
				return
			case <-timer.C:
			}
		}
		select {
		case <-stop:
			return
		default:
		}
		p.mu.Lock()
		_ = p.out.Send(t.Msg)
		key := [2]byte{t.Msg[0] & 0x0F, t.Msg[1]}
		if t.Msg[0]&0xF0 == 0x90 {
			sounding[key] = true
		} else {
			delete(sounding, key)
		}
		p.mu.Unlock()
	}
	p.mu.Lock()
	p.playing = false
	p.mu.Unlock()
}

// Stop ends playback: it sends note-off for every note still sounding and
// "all notes off" (CC 123) on every channel the sequence uses. Stop when
// nothing has played does nothing.
func (p *Player) Stop() {
	p.playMu.Lock()
	defer p.playMu.Unlock()
	p.stopLocked()
}

// stopLocked is Stop for callers that hold playMu.
func (p *Player) stopLocked() {
	p.mu.Lock()
	stop, done := p.stop, p.done
	p.stop, p.done = nil, nil
	p.mu.Unlock()
	if stop == nil {
		return
	}
	close(stop)
	<-done

	p.mu.Lock()
	defer p.mu.Unlock()
	for key := range p.sounding {
		_ = p.out.Send([]byte{0x80 | key[0], key[1], 0})
	}
	for ch := range p.channels {
		_ = p.out.Send([]byte{0xB0 | ch, 123, 0})
	}
	p.sounding, p.channels = nil, nil
	p.playing = false
	p.sequence = nil
}

// Status reports whether the player is playing and where it is.
func (p *Player) Status() PlayStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.playing || p.sequence == nil {
		return PlayStatus{}
	}
	bpm := p.sequence.BPM
	if bpm <= 0 {
		bpm = 120
	}
	tick := uint32(time.Since(p.start).Seconds() * bpm * seq.PPQN / 60)
	return PlayStatus{Playing: true, Tick: tick, Pos: seqtext.FormatPos(p.sequence, tick)}
}
