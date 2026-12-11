package midiport

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

func TestUnpackShort(t *testing.T) {
	cases := []struct {
		dw   uint32
		want []byte
	}{
		{0x00403C90, []byte{0x90, 0x3C, 0x40}}, // note-on ch 1, note 60, vel 64
		{0x000005C0, []byte{0xC0, 0x05}},       // program change: one data byte
		{0x00007BB9, []byte{0xB9, 0x7B, 0x00}}, // CC 123 on ch 10
		{0x000020D0, []byte{0xD0, 0x20}},       // channel pressure: one data byte
		{0x00000000, nil},                      // no status byte
	}
	for _, c := range cases {
		if got := unpackShort(c.dw); !bytes.Equal(got, c.want) {
			t.Errorf("unpackShort(%#08x) = % x, want % x", c.dw, got, c.want)
		}
	}
}

func TestPackShort(t *testing.T) {
	if got := packShort([]byte{0x90, 0x3C, 0x40}); got != 0x00403C90 {
		t.Errorf("packShort = %#08x, want 0x00403c90", got)
	}
	if got := packShort([]byte{0xC0, 0x05}); got != 0x000005C0 {
		t.Errorf("packShort = %#08x, want 0x000005c0", got)
	}
}

func TestOpenUnknownDevice(t *testing.T) {
	if _, err := OpenOut("No Such MIDI Device 12345"); !errors.Is(err, ErrNotFound) {
		t.Errorf("OpenOut(unknown) error = %v, want ErrNotFound", err)
	}
	if _, err := OpenIn("No Such MIDI Device 12345", nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("OpenIn(unknown) error = %v, want ErrNotFound", err)
	}
}

// Listing ports must work on every machine, with or without MIDI hardware.
func TestListDevices(t *testing.T) {
	ins, err := Inputs()
	if err != nil {
		t.Fatalf("Inputs: %v", err)
	}
	outs, err := Outputs()
	if err != nil {
		t.Fatalf("Outputs: %v", err)
	}
	for _, d := range append(ins, outs...) {
		if d.Name == "" {
			t.Errorf("device %d has no name", d.ID)
		}
	}
	t.Logf("inputs: %v", ins)
	t.Logf("outputs: %v", outs)
}

func TestFindDevice(t *testing.T) {
	devs := []Device{{0, "Port A"}, {1, "Port B"}, {2, "Port B"}}
	if id, err := findDevice(devs, "Port B"); err != nil || id != 1 {
		t.Errorf("findDevice(Port B) = %d, %v; want first match 1", id, err)
	}
	if _, err := findDevice(devs, "port b"); !errors.Is(err, ErrNotFound) {
		t.Errorf("name match must be exact; got %v", err)
	}
}

// loopbackPort is a virtual MIDI cable (LoopBe1): output comes back as input.
const loopbackPort = "LoopBe Internal MIDI"

// Sends a note through the virtual cable and hears it come back. Skips on
// machines without LoopBe.
func TestLoopbackSendReceive(t *testing.T) {
	outs, _ := Outputs()
	ins, _ := Inputs()
	if _, err := findDevice(outs, loopbackPort); err != nil {
		t.Skip("no " + loopbackPort + " output")
	}
	if _, err := findDevice(ins, loopbackPort); err != nil {
		t.Skip("no " + loopbackPort + " input")
	}
	got := make(chan []byte, 8)
	in, err := OpenIn(loopbackPort, func(msg []byte, _ time.Time) { got <- msg })
	if err != nil {
		t.Fatalf("OpenIn: %v", err)
	}
	defer func() { _ = in.Close() }()
	out, err := OpenOut(loopbackPort)
	if err != nil {
		t.Fatalf("OpenOut: %v", err)
	}
	defer func() { _ = out.Close() }()

	want := []byte{0x9F, 60, 1} // channel 16, middle C, velocity 1
	if err := out.Send(want); err != nil {
		t.Fatal(err)
	}
	_ = out.Send([]byte{0x8F, 60, 0})
	select {
	case msg := <-got:
		if !bytes.Equal(msg, want) {
			t.Errorf("received % x, want % x", msg, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("nothing came back through the loopback cable in 2 s")
	}
	if err := out.Send([]byte{0x90, 1, 2, 3}); err == nil {
		t.Error("a 4-byte short message was accepted")
	}
}
