// Package midiport lists and opens the computer's MIDI ports without cgo:
// winmm on Windows, nothing on other systems (lists are empty and opens
// return ErrNotFound). The editor uses it to hear the MPC's pads and to play
// sequences to the MPC.
package midiport

import (
	"errors"
	"time"
)

// ErrNotFound is returned when no MIDI port has the requested name.
var ErrNotFound = errors.New("midi port not found")

// Device is one MIDI port as the system names it.
type Device struct {
	ID   int
	Name string
}

// Out is an open MIDI output port.
type Out interface {
	// Send sends one short MIDI message (status byte plus 1 or 2 data bytes).
	Send(msg []byte) error
	Close() error
}

// In is an open MIDI input port. Messages arrive on the callback given to OpenIn.
type In interface {
	Close() error
}

// dataLen is the number of data bytes that follow a status byte.
func dataLen(status byte) int {
	switch status & 0xF0 {
	case 0x80, 0x90, 0xA0, 0xB0, 0xE0:
		return 2
	case 0xC0, 0xD0:
		return 1
	}
	switch status {
	case 0xF1, 0xF3: // time code quarter frame, song select
		return 1
	case 0xF2: // song position
		return 2
	}
	return 0
}

// unpackShort turns a winmm short message (status in the low byte, then the
// data bytes) into the status byte and the 1 or 2 data bytes it carries.
// It returns nil when the low byte is not a status byte.
func unpackShort(dw uint32) []byte {
	status := byte(dw)
	if status < 0x80 {
		return nil
	}
	msg := []byte{status, byte(dw >> 8), byte(dw >> 16)}
	return msg[:1+dataLen(status)]
}

// packShort is the reverse of unpackShort: a short message as a winmm DWORD.
func packShort(msg []byte) uint32 {
	var dw uint32
	for i := 0; i < len(msg) && i < 3; i++ {
		dw |= uint32(msg[i]) << (8 * i)
	}
	return dw
}

// findDevice returns the ID of the first device with exactly this name.
func findDevice(devices []Device, name string) (int, error) {
	for _, d := range devices {
		if d.Name == name {
			return d.ID, nil
		}
	}
	return 0, ErrNotFound
}

// handler receives one incoming MIDI message and the time it arrived.
type handler = func(msg []byte, at time.Time)
