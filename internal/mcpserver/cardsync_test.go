package mcpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeCardEditor fakes /api/mpc/*: each job goes through the given states
// on successive polls; answers are recorded.
type fakeCardEditor struct {
	mu       sync.Mutex
	states   []map[string]any
	polls    int
	started  []string // "get" or "send?<form>"
	answers  []string
	startErr string
}

func (f *fakeCardEditor) start(t *testing.T) *Tools {
	t.Helper()
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("/api/mpc/get", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.startErr != "" {
			reply(w, 409, map[string]any{"error": f.startErr})
			return
		}
		_ = r.ParseForm()
		f.started = append(f.started, "get?"+r.Form.Encode())
		reply(w, 202, map[string]any{"job": "get"})
	})
	mux.HandleFunc("/api/mpc/send", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.startErr != "" {
			reply(w, 409, map[string]any{"error": f.startErr})
			return
		}
		f.started = append(f.started, "send?"+r.Form.Encode())
		reply(w, 202, map[string]any{"job": "send", "label": "Kit.pgm + 1 sample"})
	})
	mux.HandleFunc("/api/mpc/job", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		i := f.polls
		if i >= len(f.states) {
			i = len(f.states) - 1
		}
		f.polls++
		reply(w, 200, f.states[i])
	})
	mux.HandleFunc("/api/mpc/answer", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		defer f.mu.Unlock()
		f.answers = append(f.answers, r.FormValue("replace"))
		reply(w, 200, map[string]any{"ok": true})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &Tools{EditorURL: srv.URL, HTTP: srv.Client(), cardPoll: time.Millisecond}
}

func job(state string, steps []string, summary, errMsg string, conflicts ...string) map[string]any {
	return map[string]any{"state": state, "steps": steps, "summary": summary, "error": errMsg, "conflicts": conflicts}
}

// by sets who started the job and its kind.
func by(j map[string]any, who, kind string) map[string]any {
	j["by"], j["kind"] = who, kind
	return j
}

func TestGetFromMPCTool(t *testing.T) {
	f := &fakeCardEditor{states: []map[string]any{
		job("running", []string{`Hands off the MPC until this says "Done".`}, "", ""),
		job("done", []string{`Hands off the MPC until this says "Done".`, "✓ 2 new files, 0 changed files copied (5 unchanged)"}, "Done.", ""),
	}}
	tools := f.start(t)

	out, err := tools.GetFromMPC()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "✓ 2 new files") || !strings.HasSuffix(out, "Done.") {
		t.Errorf("out = %q", out)
	}
	if len(f.started) != 1 || f.started[0] != "get?by=claude" {
		t.Errorf("started = %v", f.started)
	}
}

func TestGetFromMPCToolReportsFailure(t *testing.T) {
	f := &fakeCardEditor{states: []map[string]any{
		job("failed", []string{"x"}, "", "The card did not appear. Press MAIN on the MPC and try again."),
	}}
	_, err := f.start(t).GetFromMPC()
	if err == nil || !strings.Contains(err.Error(), "The card did not appear.") {
		t.Errorf("err = %v", err)
	}
}

func TestGetFromMPCToolJoinsRunningJob(t *testing.T) {
	f := &fakeCardEditor{startErr: "A Get or Send is already running.", states: []map[string]any{
		by(job("done", []string{"a"}, "Done.", ""), "claude", "get"),
	}}
	out, err := f.start(t).GetFromMPC()
	if err != nil || !strings.HasSuffix(out, "Done.") {
		t.Errorf("out = %q, err = %v", out, err)
	}
}

func TestSendToMPCToolStopsAtConflict(t *testing.T) {
	f := &fakeCardEditor{states: []map[string]any{
		job("needs_answer", []string{"a"}, "", "", "Kit/Kit.pgm"),
		job("done", []string{"a", "Nothing was sent."}, "Nothing was sent.\nDone.", ""),
	}}
	tools := f.start(t)

	out, err := tools.SendToMPC("", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.answers) != 1 || f.answers[0] != "no" {
		t.Errorf("answers = %v, want one 'no'", f.answers)
	}
	for _, want := range []string{"Kit/Kit.pgm", "Ask the user", "replace=true"} {
		if !strings.Contains(out, want) {
			t.Errorf("out %q missing %q", out, want)
		}
	}
}

func TestSendToMPCToolReplaceAfterYes(t *testing.T) {
	f := &fakeCardEditor{states: []map[string]any{
		job("needs_answer", []string{"a"}, "", "", "Kit/Kit.pgm"),
		job("done", []string{"a", "✓ 2 files copied (0 already on the card)"}, "On the MPC: LOAD the program to use it.\nDone.", ""),
	}}
	tools := f.start(t)

	out, err := tools.SendToMPC("SEQUENCES/Beat.SEQ", true, map[string]string{"KIT": "A/KIT.pgm"})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.answers) != 1 || f.answers[0] != "yes" {
		t.Errorf("answers = %v, want one 'yes'", f.answers)
	}
	if !strings.Contains(f.started[0], "seq=SEQUENCES%2FBeat.SEQ") || !strings.Contains(f.started[0], "pick.KIT=A%2FKIT.pgm") {
		t.Errorf("form = %q", f.started[0])
	}
	if !strings.Contains(out, "LOAD the program") {
		t.Errorf("out = %q", out)
	}
}

func TestCardToolDescriptionsSafety(t *testing.T) {
	for _, d := range []string{getFromMPCDescription, sendToMPCDescription} {
		if !strings.Contains(d, "Hands off the MPC") {
			t.Errorf("description lacks the hands-off rule: %q", d)
		}
	}
	if !strings.Contains(sendToMPCDescription, "replace=true only after the user said yes") {
		t.Error("send_to_mpc description must say replace=true only after the user's yes")
	}
}

func TestSendToMPCToolNeverAnswersThePagesQuestion(t *testing.T) {
	f := &fakeCardEditor{startErr: "A Get or Send is already running.", states: []map[string]any{
		by(job("needs_answer", []string{"a"}, "", "", "Kit/Kit.pgm"), "page", "send"),
	}}
	_, err := f.start(t).SendToMPC("", true, nil)
	if err == nil || !strings.Contains(err.Error(), "started on the editor page") {
		t.Errorf("err = %v", err)
	}
	if len(f.answers) != 0 {
		t.Errorf("answered the page's question: %v", f.answers)
	}
}

func TestGetFromMPCToolDoesNotJoinASend(t *testing.T) {
	f := &fakeCardEditor{startErr: "A Get or Send is already running.", states: []map[string]any{
		by(job("needs_answer", []string{"a"}, "", "", "Kit/Kit.pgm"), "claude", "send"),
	}}
	_, err := f.start(t).GetFromMPC()
	if err == nil || !strings.Contains(err.Error(), "A Send to MPC is running") {
		t.Errorf("err = %v", err)
	}
	if len(f.answers) != 0 {
		t.Errorf("answered another job's question: %v", f.answers)
	}
}
