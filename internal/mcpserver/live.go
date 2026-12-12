package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/maxgarvey/mpc_editor/internal/buttons"
	"github.com/maxgarvey/mpc_editor/internal/db"
	"github.com/maxgarvey/mpc_editor/internal/seq"
)

// liveTimeout bounds every call to the running editor.
const liveTimeout = 3 * time.Second

// buttonTimeout bounds press_buttons: the editor pauses 200 ms per press, and
// a list holds up to 64 presses (about 13 s).
const buttonTimeout = 20 * time.Second

const (
	msgEditorDown  = "The MPC Editor is not running. Start mpc_editor.exe first."
	msgAskProgram  = "Which program is loaded on the MPC? Tell me its file name, and I will remember it for this session."
	defaultRecentN = 5
)

type recentHit struct {
	At       string `json:"at"`
	Channel  int    `json:"channel"`
	Note     int    `json:"note"`
	Velocity int    `json:"velocity"`
	Pad      string `json:"pad"`
	Sample   string `json:"sample"`
	Program  string `json:"program"`
}

type recentReply struct {
	Hits    []recentHit `json:"hits"`
	Program string      `json:"program"`
}

// editor calls the running editor and decodes a JSON reply into out. A
// connection failure becomes msgEditorDown; an error status becomes the
// editor's own "error" message.
func (t *Tools) editor(method, path string, form url.Values, out any) error {
	return t.editorWithin(liveTimeout, method, path, form, out)
}

// editorWithin is editor with its own time limit.
func (t *Tools) editorWithin(limit time.Duration, method, path string, form url.Values, out any) error {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	u := strings.TrimRight(t.EditorURL, "/") + path
	var body io.Reader
	if method == http.MethodGet && len(form) > 0 {
		u += "?" + form.Encode()
	} else if method == http.MethodPost {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	client := t.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New(msgEditorDown)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return errors.New(msgEditorDown)
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &e) == nil && e.Error != "" {
			return errors.New(e.Error)
		}
		return fmt.Errorf("The MPC Editor answered %s.", resp.Status)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("The MPC Editor sent a reply that cannot be read: %v", err)
	}
	return nil
}

// programArg turns the program name the user gave into a full path the
// editor can open (it may use another workspace): the exact path when it exists, else the first
// .PGM whose file name matches (without case, with or without ".pgm").
func (t *Tools) programArg(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if p, err := t.Resolve(name); err == nil {
		if files, _ := t.findFiles(".pgm"); len(files) > 0 {
			for _, f := range files {
				if strings.EqualFold(f, p) {
					return f
				}
			}
			base := filepath.Base(name)
			for _, f := range files {
				b := filepath.Base(f)
				if strings.EqualFold(b, base) || strings.EqualFold(strings.TrimSuffix(b, filepath.Ext(b)), base) {
					return f
				}
			}
		}
	}
	return name
}

// recent asks the editor for the last n pad hits, using program (or the
// program remembered for this session) to name the pads.
func (t *Tools) recent(n int, program string) (recentReply, error) {
	if strings.TrimSpace(program) != "" {
		t.loadedProgram = t.programArg(program)
	}
	if n < 1 {
		n = defaultRecentN
	}
	form := url.Values{"n": {fmt.Sprint(n)}}
	if t.loadedProgram != "" {
		form.Set("program", t.loadedProgram)
	}
	var reply recentReply
	err := t.editor(http.MethodGet, "/api/midi/recent", form, &reply)
	return reply, err
}

// progName shows a program path from the editor as a workspace-relative
// path when it is inside our workspace, else as its file name.
func (t *Tools) progName(p string) string {
	if p == "" || !filepath.IsAbs(p) {
		return p
	}
	if r, err := filepath.Rel(t.Workspace, p); err == nil && !strings.HasPrefix(r, "..") {
		return filepath.ToSlash(r)
	}
	return filepath.Base(p)
}

func hitLine(h recentHit) string {
	pad := h.Pad
	if pad == "" {
		pad = "?"
	}
	line := fmt.Sprintf("Pad %s · note %d (%s) · velocity %d", pad, h.Note, seq.NoteName(byte(h.Note)), h.Velocity)
	if h.Sample != "" {
		line += " · sample " + h.Sample
	}
	if h.Program != "" {
		line += " · program " + h.Program
	}
	return line
}

// WhatWasPlayed lists the last n pads hit on the MPC, newest first. When
// program is given it is remembered for this session.
func (t *Tools) WhatWasPlayed(n int, program string) (string, error) {
	reply, err := t.recent(n, program)
	if err != nil {
		return "", err
	}
	for i := range reply.Hits {
		reply.Hits[i].Program = t.progName(reply.Hits[i].Program)
	}
	if len(reply.Hits) == 0 {
		return "No pad hits yet. Hit a pad on the MPC, then ask again. (The MPC's MIDI OUT must go to the PC's MIDI In, and the editor's MIDI input must be set in Settings.)\n", nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Last %s, newest first:\n", plural(len(reply.Hits), "pad hit", "pad hits"))
	for _, h := range reply.Hits {
		b.WriteString(hitLine(h) + "\n")
	}
	if reply.Program == "" && t.loadedProgram == "" {
		b.WriteString(msgAskProgram + "\n")
	} else if reply.Program == "" {
		fmt.Fprintf(&b, "Program %s could not be opened, so pads are not named.\n", t.progName(t.loadedProgram))
	}
	return b.String(), nil
}

// NameSound gives a name to the newest pad hit: its sample (kind "sample",
// the default) or its program (kind "program").
func (t *Tools) NameSound(name, kind string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("A name is required.")
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = "sample"
	}
	if kind != "sample" && kind != "program" {
		return "", fmt.Errorf("Kind must be \"sample\" or \"program\"; got %q.", kind)
	}
	if t.DB == nil {
		return "", errors.New("The editor's database is not open, so names cannot be saved.")
	}
	reply, err := t.recent(1, "")
	if err != nil {
		return "", err
	}
	if len(reply.Hits) == 0 {
		return "", errors.New("No pad hits yet. Hit the pad on the MPC first, then name it.")
	}
	h := reply.Hits[0]
	h.Program = t.progName(h.Program)
	ctx, cancel := context.WithTimeout(context.Background(), liveTimeout)
	defer cancel()
	switch kind {
	case "program":
		if h.Program == "" {
			return "", errors.New(msgAskProgram)
		}
		if _, err := db.AddSoundName(ctx, t.DB, db.SoundName{Name: name, Kind: "program", Program: h.Program}); err != nil {
			return "", err
		}
		return fmt.Sprintf("Saved: %q = program %s.", name, h.Program), nil
	default:
		if h.Sample == "" {
			if h.Program == "" {
				return "", errors.New("The last hit has no sample name because the program is not known. " + msgAskProgram)
			}
			return "", fmt.Errorf("The last hit (note %d) has no sample in %s. Hit a pad that has a sample.", h.Note, h.Program)
		}
		sn := db.SoundName{Name: name, Kind: "sample", Sample: h.Sample, Program: h.Program, Pad: h.Pad}
		if _, err := db.AddSoundName(ctx, t.DB, sn); err != nil {
			return "", err
		}
		return fmt.Sprintf("Saved: %q = %s (heard on %s in %s).", name, h.Sample, h.Pad, h.Program), nil
	}
}

// ListSounds lists every saved sound name.
func (t *Tools) ListSounds() (string, error) {
	if t.DB == nil {
		return "", errors.New("The editor's database is not open.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), liveTimeout)
	defer cancel()
	names, err := db.ListSoundNames(ctx, t.DB)
	if err != nil {
		return "", err
	}
	if len(names) == 0 {
		return "No sound names saved yet. Hit a pad on the MPC, then use name_sound.\n", nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s:\n", plural(len(names), "saved sound name", "saved sound names"))
	for _, n := range names {
		if n.Kind == "program" {
			fmt.Fprintf(&b, "%q — program %s\n", n.Name, n.Program)
			continue
		}
		line := fmt.Sprintf("%q — sample %s", n.Name, n.Sample)
		if n.Pad != "" {
			line += " on pad " + n.Pad
		}
		if n.Program != "" {
			line += " in " + n.Program
		}
		b.WriteString(line + "\n")
	}
	return b.String(), nil
}

type playReply struct {
	Playing bool   `json:"playing"`
	Pos     string `json:"pos"`
}

// PlaySequence asks the editor to play a workspace sequence on the MPC.
func (t *Tools) PlaySequence(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("A path is required.")
	}
	p, err := t.Resolve(path)
	if err != nil {
		return "", err
	}
	// Send the full path: the editor resolves relative paths against its own
	// workspace, which can differ from ours (--workspace).
	var reply playReply
	if err := t.editor(http.MethodPost, "/api/midi/play", url.Values{"path": {p}}, &reply); err != nil {
		if strings.Contains(err.Error(), "outside the workspace") {
			return "", fmt.Errorf("The MPC Editor uses a different workspace from mine (%s). "+
				"Set the same workspace in the editor's Settings, or start me without --workspace.", t.Workspace)
		}
		return "", err
	}
	return fmt.Sprintf("Playing %s on the MPC. Use stop_playback to stop.", t.rel(p)), nil
}

// StopPlayback stops playback and silences the MPC.
func (t *Tools) StopPlayback() (string, error) {
	if err := t.editor(http.MethodPost, "/api/midi/stop", nil, nil); err != nil {
		return "", err
	}
	return "Stopped. All notes off was sent to the MPC.", nil
}

// PressButtons presses MPC buttons through the editor (JJOS note-to-button
// map, channel 16). fromMain nil means true: MAIN is pressed first.
func (t *Tools) PressButtons(keys string, fromMain *bool) (string, error) {
	if strings.TrimSpace(keys) == "" {
		return "", errors.New("No buttons given. Give one or more button names, separated by commas. Use list_buttons to see the names.")
	}
	main := fromMain == nil || *fromMain
	var reply struct {
		Pressed []string `json:"pressed"`
	}
	form := url.Values{"keys": {keys}, "from_main": {strconv.FormatBool(main)}}
	if err := t.editorWithin(buttonTimeout, http.MethodPost, "/api/midi/buttons", form, &reply); err != nil {
		return "", err
	}
	return "Pressed on the MPC: " + strings.Join(reply.Pressed, ", ") + ".", nil
}

// ListButtons lists every button press_buttons can press, and how to write keys.
func (t *Tools) ListButtons() string {
	var b strings.Builder
	b.WriteString("MPC buttons that press_buttons can press (JJOS note-to-button map, MIDI channel 16):\n")
	for _, p := range buttons.List() {
		fmt.Fprintf(&b, "%s — note %d\n", p.Name, p.Note)
	}
	b.WriteString("\nHow to write keys: separate them with commas, for example \"MAIN, F3, CURSOR DOWN x2, 90, ENTER\". " +
		"Add x3 after a name to press it 3 times. A number such as 90 presses one number key per digit. " +
		"Also accepted: UP, DOWN, LEFT, RIGHT, DUB, BAR>>, <<BAR, STEP>>, <<STEP, TRACK SELECT 3. " +
		"Say REC for the record button and RECORD MODE for the Record screen. At most 64 presses per call.\n" +
		"Not in the map: track mute/solo, SHIFT, UNDO, ERASE, TAP TEMPO, MIDI/SYNC.")
	return b.String()
}
