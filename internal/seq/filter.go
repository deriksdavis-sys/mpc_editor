package seq

// FilterTrack returns a sequence that holds only the events of one track, for
// the grid's track view. track < 0 means "all tracks" and returns s itself.
// Otherwise the result is a shallow copy of s (same BPM, bars, clock map and
// track table) whose Events holds only that track's events, in their order.
// FilterTrack never modifies s: the caller may still save s.
func FilterTrack(s *Sequence, track int) *Sequence {
	if track < 0 {
		return s
	}
	cp := *s
	cp.Events = make([]Event, 0, len(s.Events)) // new array: never write into s.Events
	for _, ev := range s.Events {
		if ev.Track == track {
			cp.Events = append(cp.Events, ev)
		}
	}
	return &cp
}

// TracksWithNotes returns the tracks that have at least one note event, in
// track-index order. The track picker lists only these.
func TracksWithNotes(s *Sequence) []Track {
	var has [trackCount]bool
	for _, ev := range s.Events {
		if ev.IsNote() && ev.Track >= 0 && ev.Track < trackCount {
			has[ev.Track] = true
		}
	}
	var out []Track
	for i, ok := range has {
		if ok {
			t := s.Tracks[i]
			t.Index = i
			out = append(out, t)
		}
	}
	return out
}
