//go:build !windows

package midiport

// Inputs returns no ports: MIDI is only supported on Windows for now.
func Inputs() ([]Device, error) { return nil, nil }

// Outputs returns no ports: MIDI is only supported on Windows for now.
func Outputs() ([]Device, error) { return nil, nil }

// OpenOut always returns ErrNotFound on this system.
func OpenOut(name string) (Out, error) { return nil, ErrNotFound }

// OpenIn always returns ErrNotFound on this system.
func OpenIn(name string, onMsg handler) (In, error) { return nil, ErrNotFound }
