package mcpserver

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// cardJobLimit bounds one get_from_mpc / send_to_mpc call. A longer job goes
// on in the editor; calling the tool again joins it.
const cardJobLimit = 120 * time.Second

type cardJobState struct {
	State     string   `json:"state"`
	Steps     []string `json:"steps"`
	Conflicts []string `json:"conflicts"`
	Summary   string   `json:"summary"`
	Error     string   `json:"error"`
}

// GetFromMPC runs Get from MPC in the editor and waits for it to finish.
func (t *Tools) GetFromMPC() (string, error) {
	if err := t.startCardJob("/api/mpc/get", url.Values{}); err != nil {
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
	if err := t.startCardJob("/api/mpc/send", form); err != nil {
		return "", err
	}
	return t.finishCardJob(replace)
}

// startCardJob starts a job. A job already running is joined, not an error:
// Claude may call again after a time-out.
func (t *Tools) startCardJob(path string, form url.Values) error {
	err := t.editor(http.MethodPost, path, form, nil)
	if err != nil && err.Error() == "A Get or Send is already running." {
		return nil
	}
	return err
}

// finishCardJob polls the job until it ends and returns its steps and summary.
func (t *Tools) finishCardJob(replace bool) (string, error) {
	poll := t.cardPoll
	if poll == 0 {
		poll = 500 * time.Millisecond
	}
	var conflicts []string
	deadline := time.Now().Add(cardJobLimit)
	for time.Now().Before(deadline) {
		var j cardJobState
		if err := t.editor(http.MethodGet, "/api/mpc/job", nil, &j); err != nil {
			return "", err
		}
		switch j.State {
		case "needs_answer":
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
