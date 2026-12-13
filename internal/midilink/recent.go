// Package midilink connects the editor to the MPC over MIDI: it remembers the
// pads you just hit (so you can say "this one") and plays a sequence to a MIDI
// output port with correct timing.
package midilink

import (
	"sync"
	"time"
)

// Hit is one pad hit heard from the MPC: a note-on with velocity > 0.
type Hit struct {
	At       time.Time
	Channel  int // 1–16
	Note     int
	Velocity int
}

// Recent keeps the last hits in a ring buffer. It is safe for concurrent use:
// Feed runs on the MIDI driver's thread.
type Recent struct {
	mu   sync.Mutex
	hits []Hit // ring buffer
	next int   // index of the next write
	n    int   // number of stored hits

	subs map[int]chan Hit // Subscribe's listeners
	nsub int              // next subscriber id
}

// NewRecent returns a Recent that keeps up to capacity hits (32 if capacity <= 0).
func NewRecent(capacity int) *Recent {
	if capacity <= 0 {
		capacity = 32
	}
	return &Recent{hits: make([]Hit, capacity)}
}

// Feed records msg if it is a note-on with velocity > 0; other messages
// (note-off, note-on with velocity 0, controllers, clock) are ignored.
func (r *Recent) Feed(msg []byte, at time.Time) {
	if len(msg) < 3 || msg[0]&0xF0 != 0x90 || msg[2] == 0 {
		return
	}
	h := Hit{At: at, Channel: int(msg[0]&0x0F) + 1, Note: int(msg[1]), Velocity: int(msg[2])}
	r.mu.Lock()
	r.hits[r.next] = h
	r.next = (r.next + 1) % len(r.hits)
	if r.n < len(r.hits) {
		r.n++
	}
	for _, ch := range r.subs {
		select {
		case ch <- h:
		default: // a slow listener loses the hit; the MIDI thread never waits
		}
	}
	r.mu.Unlock()
}

// Subscribe returns a channel that gets each new hit (the stored hits stay
// for Last). cancel stops the hits and closes the channel.
func (r *Recent) Subscribe() (hits <-chan Hit, cancel func()) {
	ch := make(chan Hit, 16)
	r.mu.Lock()
	if r.subs == nil {
		r.subs = map[int]chan Hit{}
	}
	id := r.nsub
	r.nsub++
	r.subs[id] = ch
	r.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			r.mu.Lock()
			delete(r.subs, id)
			r.mu.Unlock()
			close(ch)
		})
	}
}

// Last returns up to n hits, newest first.
func (r *Recent) Last(n int) []Hit {
	r.mu.Lock()
	defer r.mu.Unlock()
	n = min(n, r.n)
	out := make([]Hit, 0, max(n, 0))
	for i := 1; i <= n; i++ {
		out = append(out, r.hits[(r.next-i+len(r.hits))%len(r.hits)])
	}
	return out
}
