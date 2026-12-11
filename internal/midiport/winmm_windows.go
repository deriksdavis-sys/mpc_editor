//go:build windows

package midiport

import (
	"errors"
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winmm = windows.NewLazySystemDLL("winmm.dll")

	procMidiInGetNumDevs   = winmm.NewProc("midiInGetNumDevs")
	procMidiInGetDevCapsW  = winmm.NewProc("midiInGetDevCapsW")
	procMidiInOpen         = winmm.NewProc("midiInOpen")
	procMidiInStart        = winmm.NewProc("midiInStart")
	procMidiInStop         = winmm.NewProc("midiInStop")
	procMidiInReset        = winmm.NewProc("midiInReset")
	procMidiInClose        = winmm.NewProc("midiInClose")
	procMidiOutGetNumDevs  = winmm.NewProc("midiOutGetNumDevs")
	procMidiOutGetDevCapsW = winmm.NewProc("midiOutGetDevCapsW")
	procMidiOutOpen        = winmm.NewProc("midiOutOpen")
	procMidiOutShortMsg    = winmm.NewProc("midiOutShortMsg")
	procMidiOutReset       = winmm.NewProc("midiOutReset")
	procMidiOutClose       = winmm.NewProc("midiOutClose")
)

const (
	callbackFunction = 0x00030000 // CALLBACK_FUNCTION
	mimData          = 0x3C3      // MIM_DATA: a short message arrived
)

// midiInCaps is MIDIINCAPSW (mmsystem.h packs to 1 byte; every field here is
// already on its natural boundary, so the Go layout matches: 76 bytes).
type midiInCaps struct {
	Mid, Pid      uint16
	DriverVersion uint32
	Pname         [32]uint16
	Support       uint32
}

// midiOutCaps is MIDIOUTCAPSW (84 bytes, same layout note as midiInCaps).
type midiOutCaps struct {
	Mid, Pid      uint16
	DriverVersion uint32
	Pname         [32]uint16
	Technology    uint16
	Voices        uint16
	Notes         uint16
	ChannelMask   uint16
	Support       uint32
}

func mmErr(call string, r uintptr) error {
	if r == 0 {
		return nil
	}
	return fmt.Errorf("winmm %s: error %d", call, r)
}

// Inputs lists the MIDI input ports.
func Inputs() ([]Device, error) {
	if err := winmm.Load(); err != nil {
		return nil, err
	}
	n, _, _ := procMidiInGetNumDevs.Call()
	var out []Device
	for i := uintptr(0); i < n; i++ {
		var caps midiInCaps
		r, _, _ := procMidiInGetDevCapsW.Call(i, uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps))
		if r != 0 {
			continue
		}
		out = append(out, Device{ID: int(i), Name: windows.UTF16ToString(caps.Pname[:])})
	}
	return out, nil
}

// Outputs lists the MIDI output ports.
func Outputs() ([]Device, error) {
	if err := winmm.Load(); err != nil {
		return nil, err
	}
	n, _, _ := procMidiOutGetNumDevs.Call()
	var out []Device
	for i := uintptr(0); i < n; i++ {
		var caps midiOutCaps
		r, _, _ := procMidiOutGetDevCapsW.Call(i, uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps))
		if r != 0 {
			continue
		}
		out = append(out, Device{ID: int(i), Name: windows.UTF16ToString(caps.Pname[:])})
	}
	return out, nil
}

type winOut struct {
	mu     sync.Mutex
	handle uintptr
}

// OpenOut opens the output port with exactly this name.
func OpenOut(name string) (Out, error) {
	devs, err := Outputs()
	if err != nil {
		return nil, err
	}
	id, err := findDevice(devs, name)
	if err != nil {
		return nil, err
	}
	var h uintptr
	r, _, _ := procMidiOutOpen.Call(uintptr(unsafe.Pointer(&h)), uintptr(id), 0, 0, 0)
	if err := mmErr("midiOutOpen", r); err != nil {
		return nil, err
	}
	return &winOut{handle: h}, nil
}

func (o *winOut) Send(msg []byte) error {
	if len(msg) == 0 || len(msg) > 3 {
		return fmt.Errorf("midi: short message must be 1–3 bytes, got %d", len(msg))
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.handle == 0 {
		return errors.New("midi: output is closed")
	}
	r, _, _ := procMidiOutShortMsg.Call(o.handle, uintptr(packShort(msg)))
	return mmErr("midiOutShortMsg", r)
}

func (o *winOut) Close() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.handle == 0 {
		return nil
	}
	_, _, _ = procMidiOutReset.Call(o.handle)
	r, _, _ := procMidiOutClose.Call(o.handle)
	o.handle = 0
	return mmErr("midiOutClose", r)
}

// Incoming messages: winmm calls one shared callback (syscall.NewCallback
// cannot free callbacks, so make only one) with the port's instance number.
var (
	inMu       sync.Mutex
	inHandlers         = map[uintptr]handler{}
	inNext     uintptr = 1
	inCallback         = syscall.NewCallback(midiInProc)
)

func midiInProc(hMidiIn, wMsg, instance, param1, param2 uintptr) uintptr {
	if wMsg != mimData {
		return 0
	}
	inMu.Lock()
	h := inHandlers[instance]
	inMu.Unlock()
	if h != nil {
		if msg := unpackShort(uint32(param1)); msg != nil {
			h(msg, time.Now())
		}
	}
	return 0
}

type winIn struct {
	mu       sync.Mutex
	handle   uintptr
	instance uintptr
}

// OpenIn opens the input port with exactly this name and calls onMsg for each
// short message (on a winmm thread: onMsg must be quick and thread-safe).
func OpenIn(name string, onMsg handler) (In, error) {
	devs, err := Inputs()
	if err != nil {
		return nil, err
	}
	id, err := findDevice(devs, name)
	if err != nil {
		return nil, err
	}
	if onMsg == nil {
		onMsg = func([]byte, time.Time) {}
	}
	inMu.Lock()
	instance := inNext
	inNext++
	inHandlers[instance] = onMsg
	inMu.Unlock()

	var h uintptr
	r, _, _ := procMidiInOpen.Call(uintptr(unsafe.Pointer(&h)), uintptr(id), inCallback, instance, callbackFunction)
	if err := mmErr("midiInOpen", r); err != nil {
		forget(instance)
		return nil, err
	}
	if r, _, _ := procMidiInStart.Call(h); r != 0 {
		_, _, _ = procMidiInClose.Call(h)
		forget(instance)
		return nil, mmErr("midiInStart", r)
	}
	return &winIn{handle: h, instance: instance}, nil
}

func forget(instance uintptr) {
	inMu.Lock()
	delete(inHandlers, instance)
	inMu.Unlock()
}

func (i *winIn) Close() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.handle == 0 {
		return nil
	}
	_, _, _ = procMidiInStop.Call(i.handle)
	_, _, _ = procMidiInReset.Call(i.handle)
	r, _, _ := procMidiInClose.Call(i.handle)
	i.handle = 0
	forget(i.instance)
	return mmErr("midiInClose", r)
}
