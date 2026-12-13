package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// chunk is one RIFF chunk: an id and its body (a pad byte is added for odd sizes).
type chunk struct {
	id   string
	body []byte
}

// pcmFmt is a 16-byte PCM fmt chunk body.
func pcmFmt(channels, rate, bits int) []byte {
	b := make([]byte, 16)
	binary.LittleEndian.PutUint16(b[0:2], 1)
	binary.LittleEndian.PutUint16(b[2:4], uint16(channels))
	binary.LittleEndian.PutUint32(b[4:8], uint32(rate))
	binary.LittleEndian.PutUint16(b[14:16], uint16(bits))
	return b
}

// riff builds a RIFF/WAVE file from chunks.
func riff(form string, chunks ...chunk) []byte {
	var body bytes.Buffer
	body.WriteString(form)
	for _, c := range chunks {
		body.WriteString(c.id)
		_ = binary.Write(&body, binary.LittleEndian, uint32(len(c.body)))
		body.Write(c.body)
		if len(c.body)%2 == 1 {
			body.WriteByte(0)
		}
	}
	var out bytes.Buffer
	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, uint32(body.Len()))
	out.Write(body.Bytes())
	return out.Bytes()
}

func writeTemp(t *testing.T, b []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "x.wav")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReadWAV_ShortFmtChunkIsAnErrorNotAPanic(t *testing.T) {
	b := riff("WAVE", chunk{"fmt ", []byte{1, 0, 1, 0}}, chunk{"data", make([]byte, 4)})
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("ReadWAV panicked: %v", r)
		}
	}()
	if _, err := ReadWAV(bytes.NewReader(b)); err == nil || !strings.Contains(err.Error(), "fmt chunk") {
		t.Fatalf("err = %v, want a fmt chunk error", err)
	}
	if _, _, err := ReadWAVHeader(writeTemp(t, b)); err == nil {
		t.Fatal("ReadWAVHeader: want an error")
	}
}

func TestReadWAV_Errors(t *testing.T) {
	notPCM := pcmFmt(1, 44100, 16)
	binary.LittleEndian.PutUint16(notPCM[0:2], 3) // float
	for name, c := range map[string]struct {
		data []byte
		want string
	}{
		"short header": {[]byte("RIFF"), "read RIFF header"},
		"not RIFF":     {[]byte("RIFX\x00\x00\x00\x00WAVE"), "not a RIFF file"},
		"not WAVE":     {riff("AVI "), "not a WAVE file"},
		"no fmt":       {riff("WAVE", chunk{"data", make([]byte, 4)}), "no fmt chunk"},
		"no data":      {riff("WAVE", chunk{"fmt ", pcmFmt(1, 44100, 16)}), "no data chunk"},
		"not PCM":      {riff("WAVE", chunk{"fmt ", notPCM}), "unsupported audio format 3"},
		"cut data":     {riff("WAVE", chunk{"fmt ", pcmFmt(1, 44100, 16)})[:36:36], "no data chunk"},
	} {
		if _, err := ReadWAV(bytes.NewReader(c.data)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
}

func TestReadWAV_DataChunkShorterThanItsSize(t *testing.T) {
	b := riff("WAVE", chunk{"fmt ", pcmFmt(1, 44100, 16)}, chunk{"data", make([]byte, 8)})
	b = b[:len(b)-4] // the file ends inside the data
	if _, err := ReadWAV(bytes.NewReader(b)); err == nil || !strings.Contains(err.Error(), "read data chunk") {
		t.Fatalf("err = %v", err)
	}
}

func TestReadWAV_SkipsOddSizedUnknownChunks(t *testing.T) {
	b := riff("WAVE",
		chunk{"LIST", []byte{1, 2, 3}}, // odd: a pad byte follows
		chunk{"fmt ", pcmFmt(2, 22050, 16)},
		chunk{"data", make([]byte, 8)})
	s, err := ReadWAV(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if s.Format.Channels != 2 || s.Format.SampleRate != 22050 || s.FrameLength != 2 {
		t.Fatalf("got %+v, %d frames", s.Format, s.FrameLength)
	}
}

func TestReadWAVHeader_DataBeforeFmtAndOddChunks(t *testing.T) {
	b := riff("WAVE",
		chunk{"data", make([]byte, 7)}, // before fmt, odd size
		chunk{"junk", []byte{9}},
		chunk{"fmt ", pcmFmt(1, 44100, 16)},
		chunk{"data", make([]byte, 10)})
	f, frames, err := ReadWAVHeader(writeTemp(t, b))
	if err != nil {
		t.Fatal(err)
	}
	if f.SampleRate != 44100 || frames != 5 {
		t.Fatalf("got %+v, %d frames, want 44100 Hz, 5 frames", f, frames)
	}
}

func TestReadWAVHeader_Errors(t *testing.T) {
	if _, _, err := ReadWAVHeader(writeTemp(t, []byte("RIF"))); err == nil {
		t.Error("short file: want an error")
	}
	if _, _, err := ReadWAVHeader(writeTemp(t, riff("AVI "))); err == nil || !strings.Contains(err.Error(), "not a WAVE file") {
		t.Errorf("not WAVE: err = %v", err)
	}
}

// failWriter accepts n bytes, then fails.
type failWriter struct{ n int }

func (w *failWriter) Write(p []byte) (int, error) {
	if len(p) > w.n {
		return 0, errors.New("disk full")
	}
	w.n -= len(p)
	return len(p), nil
}

func TestWriteWAV_ReportsAWriteErrorAtEveryStep(t *testing.T) {
	s := &Sample{Format: Format{Channels: 1, SampleRate: 44100, BitsPerSample: 16}, FrameLength: 2, Data: make([]byte, 4)}
	var full bytes.Buffer
	if err := s.WriteWAV(&full); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < full.Len(); n++ {
		if err := s.WriteWAV(&failWriter{n: n}); err == nil {
			t.Fatalf("WriteWAV with %d of %d bytes written: no error", n, full.Len())
		}
	}
}

func TestSaveWAV_BadPath(t *testing.T) {
	s := &Sample{Format: Format{Channels: 1, SampleRate: 44100, BitsPerSample: 16}}
	if err := s.SaveWAV(filepath.Join(t.TempDir(), "no", "such", "dir", "x.wav")); err == nil {
		t.Fatal("want an error")
	}
}

func TestSubRegion_ClampsTheRange(t *testing.T) {
	s := &Sample{Format: Format{Channels: 1, SampleRate: 44100, BitsPerSample: 16}, FrameLength: 4, Data: []byte{1, 0, 2, 0, 3, 0, 4, 0}}
	r := s.SubRegion(-3, 99)
	if r.FrameLength != 4 || !bytes.Equal(r.Data, s.Data) {
		t.Fatalf("got %d frames %v", r.FrameLength, r.Data)
	}
}

func TestMarkers_EmptyAndOutOfRange(t *testing.T) {
	m := NewMarkers()
	if m.Get(-1) != nil || m.Get(0) != nil {
		t.Error("Get out of range: want nil")
	}
	m.NudgeMarker(5)   // no marker: nothing happens
	m.SelectMarker(1)  // no marker: nothing happens
	m.DeleteSelected() // no marker: nothing happens
	if m.Duration() != 0 || m.Tempo(4) != -1 {
		t.Error("no sampling rate: want duration 0 and tempo -1")
	}
	m.Clear(1000, 100)
	m.Add(10)
	m.NudgeMarker(-50)
	if got := m.GetLocation(0); got != 0 {
		t.Errorf("nudge below 0: location %d, want 0", got)
	}
	if m.GetLocation(-1) != 0 || m.GetLocation(5) != 1000 {
		t.Error("GetLocation outside the markers: want 0 and maxLocation")
	}
}
