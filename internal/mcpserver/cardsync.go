package mcpserver

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// cardJobLimit bounds one get_from_mpc / send_to_mpc call. A longer job goes
// on in the editor; calling the tool again joins it.
const cardJobLimit = 120 * time.Second

type cardJobState struct {
	Kind      string   `json:"kind"` // "get" or "send"
	By        string   `json:"by"`   // "page" or "claude"
	State     string   `json:"state"`
	Steps     []string `json:"steps"`
	Conflicts []string `json:"conflicts"`
	Summary   string   `json:"summary"`
	Error     string   `json:"error"`
}

// GetFromMPC runs Get from MPC in the editor and waits for it to finish.
func (t *Tools) GetFromMPC() (string, error) {
	if err := t.startCardJob("get", url.Values{}); err != nil {
		return "", err
	}
	return t.finishCardJob(false)
}

// SendToMPC runs Send to MPC: the open program (sequence "") or a sequence
// with its programs. replace answers the conflict question; without it, a
// conflict cancels the send and the answer asks Claude to ask the user.
func (t *Tools) SendToMPC(sequence string, replace bool, picks map[string]string) (string, error) {
	form := url.Values{}
	if s := strings.TrimSpace(sequence); s != "" {
		form.Set("seq", s)
	}
	for name, path := range picks {
		form.Set("pick."+name, path)
	}
	if err := t.startCardJob("send", form); err != nil {
		return "", err
	}
	return t.finishCardJob(replace)
}

var jobNames = map[string]string{"get": "Get from MPC", "send": "Send to MPC"}

// startCardJob starts a job of kind "get" or "send". A job of the same kind
// that Claude started is joined, not an error: Claude may call again after
// a time-out. Any other running job is an error, so the tool never answers
// a question the user sees on the page.
func (t *Tools) startCardJob(kind string, form url.Values) error {
	form.Set("by", "claude")
	err := t.editor(http.MethodPost, "/api/mpc/"+kind, form, nil)
	if err == nil || err.Error() != "A Get or Send is already running." {
		return err
	}
	var j cardJobState
	if err := t.editor(http.MethodGet, "/api/mpc/job", nil, &j); err != nil {
		return err
	}
	switch {
	case j.By != "claude":
		return fmt.Errorf("A %s started on the editor page is running. Wait until the page says Done, then try again.", jobNames[j.Kind])
	case j.Kind != kind:
		return fmt.Errorf("A %s is running. Wait for it to finish, then try again.", jobNames[j.Kind])
	}
	return nil
}

// finishCardJob polls the job until it ends and returns its steps and summary.
func (t *Tools) finishCardJob(replace bool) (string, error) {
	poll := t.cardPoll
	if poll == 0 {
		poll = 500 * time.Millisecond
	}
	var conflicts []string
	answered := false
	deadline := time.Now().Add(cardJobLimit)
	for time.Now().Before(deadline) {
		var j cardJobState
		if err := t.editor(http.MethodGet, "/api/mpc/job", nil, &j); err != nil {
			return "", err
		}
		switch j.State {
		case "needs_answer":
			if answered {
				break
			}
			answered = true
			conflicts = j.Conflicts
			answer := "no"
			if replace {
				answer = "yes"
			}
			if err := t.editor(http.MethodPost, "/api/mpc/answer", url.Values{"replace": {answer}}, nil); err != nil {
				return "", err
			}
		case "done":
			out := strings.Join(j.Steps, "\n") + "\n" + j.Summary
			if !replace && len(conflicts) > 0 {
				out += "\n\nThese files were changed on the MPC since the last sync: " + strings.Join(conflicts, ", ") +
					". Ask the user if the PC versions should replace them. If the user says yes, call send_to_mpc again with replace=true."
			}
			return out, nil
		case "failed":
			return "", errors.New(strings.Join(j.Steps, "\n") + "\n" + j.Error)
		case "idle":
			return "", errors.New("The MPC Editor has no Get or Send job. Try again.")
		}
		time.Sleep(poll)
	}
	return "", errors.New("The Get or Send is still running after 2 minutes. Call the same tool again to keep waiting for it.")
}
