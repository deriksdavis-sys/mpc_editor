package server

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/maxgarvey/mpc_editor/internal/buttons"
	"github.com/maxgarvey/mpc_editor/internal/cardsync"
	"github.com/maxgarvey/mpc_editor/internal/device"
	"github.com/maxgarvey/mpc_editor/internal/pgm"
)

// Messages shown to the user (and to Claude) during a Get/Send job.
const (
	msgHandsOff      = `Hands off the MPC until this says "Done".`
	msgOpenByHand    = "Open USB mode on the MPC: MODE, then LOAD, then F3."
	msgNoCard        = "The card did not appear. Press MAIN on the MPC and try again."
	msgStopPlaying   = "Stop the sequence that the editor is playing to the MPC first."
	msgJobRunning    = "A Get or Send is already running."
	msgCardJobActive = "A Get or Send is running. Wait until it says Done."
	msgNothingSent   = "Nothing was sent."
	answerTimeout    = 10 * time.Minute
	ejectTries       = 3
	freeSpaceReserve = 1 << 20
)

// cardJob is one Get or Send run. Its fields are read by /api/mpc/job.
type cardJob struct {
	mu        sync.Mutex
	kind      string // "get" or "send"
	by        string // "page" or "claude": who started it (the MCP tools answer only their own questions)
	state     string // "running", "needs_answer", "done", "failed"
	steps     []string
	conflicts []string
	summary   []string
	err       string
	answer    chan bool
}

func (j *cardJob) step(format string, a ...any) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.steps = append(j.steps, fmt.Sprintf(format, a...))
}

func (j *cardJob) note(line string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.summary = append(j.summary, line)
}

func (j *cardJob) active() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.state == "running" || j.state == "needs_answer"
}

// cardJobActive reports whether a Get or Send is running. While it runs,
// nothing else may send MIDI to the MPC: on channel 16 a note is a button.
func (s *Server) cardJobActive() bool {
	s.cardMu.Lock()
	defer s.cardMu.Unlock()
	return s.cardJob != nil && s.cardJob.active()
}

func (j *cardJob) setState(state string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state = state
}

// snapshot returns the job as JSON-ready data.
func (j *cardJob) snapshot() map[string]any {
	j.mu.Lock()
	defer j.mu.Unlock()
	return map[string]any{
		"kind":      j.kind,
		"by":        j.by,
		"state":     j.state,
		"steps":     append([]string{}, j.steps...),
		"conflicts": append([]string{}, j.conflicts...),
		"summary":   strings.Join(j.summary, "\n"),
		"error":     j.err,
	}
}

// initCardSync sets the card seams. MPC_CARD_DIR (tests and e2e only) makes
// that folder "the card": always present, never ejected, no buttons pressed.
func (s *Server) initCardSync() {
	s.cardWait = 20 * time.Second
	s.cardWaitByHand = 120 * time.Second
	s.cardPoll = 250 * time.Millisecond
	s.cardIsFolder = false
	s.cardFind = func() (string, bool) { return device.FindCard(device.CardLabel) }
	s.cardEject = device.Eject
	if dir := os.Getenv("MPC_CARD_DIR"); dir != "" {
		s.cardIsFolder = true
		s.cardFind = func() (string, bool) {
			info, err := os.Stat(dir)
			return dir, err == nil && info.IsDir()
		}
		s.cardEject = func(string) error { return nil }
	}
	if s.sqlDB != nil {
		recs, err := cardsync.NewSQLRecords(s.sqlDB)
		if err != nil {
			log.Printf("card sync records: %v", err)
		} else {
			s.cardRecords = recs
		}
	}
}

// startCardJob starts a job unless one is running. work runs with the card
// mounted at root and returns an error to report.
func (s *Server) startCardJob(kind, by string, work func(j *cardJob, root string) error) (*cardJob, error) {
	s.cardMu.Lock()
	defer s.cardMu.Unlock()
	if s.cardJob != nil && s.cardJob.active() {
		return nil, errors.New(msgJobRunning)
	}
	if by != "claude" {
		by = "page"
	}
	j := &cardJob{kind: kind, by: by, state: "running", answer: make(chan bool, 1)}
	s.cardJob = j
	go s.runCardJob(j, work)
	return j, nil
}

// runCardJob is the USB cycle: open USB mode, wait for the card, work,
// eject, back to MAIN. After USB mode was opened, eject and MAIN always run.
func (s *Server) runCardJob(j *cardJob, work func(j *cardJob, root string) error) {
	j.step(msgHandsOff)
	press := s.canPressButtons()
	fail := func(msg string) {
		j.mu.Lock()
		j.err = msg
		j.state = "failed"
		j.mu.Unlock()
	}

	root, ok := s.cardFind()
	if !ok {
		wait := s.cardWait
		if press {
			if err := s.pressKeys("STOP, LOAD, F3", true); err != nil {
				fail("The buttons could not be pressed: " + err.Error())
				return
			}
			j.step("Opening USB mode on the MPC…")
		} else {
			j.step(msgOpenByHand)
			wait = s.cardWaitByHand
		}
		root, ok = s.waitCard(true, wait)
		if !ok {
			if press {
				_ = s.pressKeys("MAIN", false)
			}
			fail(msgNoCard)
			return
		}
	}
	j.step("✓ USB mode opened (card is drive %s)", root)

	workErr := work(j, root)

	ejected := s.cardIsFolder // a folder cannot be ejected, and does not go away
	for try := 0; try < ejectTries && !ejected; try++ {
		if err := s.cardEject(root); err != nil {
			log.Printf("eject %s (try %d): %v", root, try+1, err)
			continue
		}
		_, still := s.waitCard(false, s.cardWait)
		ejected = !still
	}
	if press {
		if err := s.pressKeys("MAIN", false); err != nil {
			log.Printf("press MAIN: %v", err)
		}
	}
	switch {
	case !ejected:
		fail(fmt.Sprintf("The card could not be ejected. Close any window that shows drive %s and press the button again.", root))
		return
	case s.cardIsFolder:
		j.step("✓ Finished with the card folder")
	case press:
		j.step("✓ Card ejected, MPC back on MAIN")
	default:
		j.step("✓ Card ejected. Press MAIN on the MPC.")
	}
	if workErr != nil {
		fail(workErr.Error())
		return
	}
	j.note("Done.")
	j.setState("done")
}

// waitCard polls until the card is present (want true) or gone (want
// false), up to limit. It returns the root and whether the card is present.
func (s *Server) waitCard(want bool, limit time.Duration) (string, bool) {
	deadline := time.Now().Add(limit)
	for {
		root, ok := s.cardFind()
		if ok == want || time.Now().After(deadline) {
			return root, ok
		}
		time.Sleep(s.cardPoll)
	}
}

// canPressButtons reports whether the job may press MPC buttons.
func (s *Server) canPressButtons() bool {
	if s.cardIsFolder {
		return false
	}
	s.midiMu.Lock()
	defer s.midiMu.Unlock()
	return s.midiOut != nil
}

// pressKeys parses and presses a button list (see internal/buttons).
func (s *Server) pressKeys(keys string, fromMain bool) error {
	presses, err := buttons.Parse(keys, fromMain)
	if err != nil {
		return err
	}
	_, err = s.pressButtons(presses)
	return err
}

// pressButtons sends each press as note-on, hold, note-off, gap. It returns
// the names pressed before any error.
func (s *Server) pressButtons(presses []buttons.Press) ([]string, error) {
	s.midiMu.Lock()
	out := s.midiOut
	s.midiMu.Unlock()
	if out == nil {
		return nil, errors.New(msgNoOutput)
	}
	names := make([]string, 0, len(presses))
	for _, p := range presses {
		if err := out.Send(p.On()); err != nil {
			return names, err
		}
		time.Sleep(s.buttonHold)
		if err := out.Send(p.Off()); err != nil {
			return names, err
		}
		names = append(names, p.Name)
		time.Sleep(s.buttonGap)
	}
	return names, nil
}

// getWork copies the card to the workspace and reloads the open program
// if the card had a newer copy of it.
func (s *Server) getWork(j *cardJob, root string) error {
	s.mu.Lock()
	ws := s.session.WorkspacePath
	s.mu.Unlock()
	res := cardsync.Get(root, ws, s.records())

	changed := len(res.Overwritten)
	j.step("✓ %s, %s copied (%d unchanged)", plural(len(res.Copied), "new file"), plural(changed, "changed file"), len(res.Skipped))
	for rel, side := range res.FromMPC {
		j.note(fmt.Sprintf("Kept your PC version of %s; the MPC's version is saved as %q.", rel, filepath.Base(side)))
	}
	for _, e := range res.Errors {
		j.note("Not copied: " + e)
	}

	s.mu.Lock()
	open := s.session.FilePath
	for _, p := range res.Overwritten {
		if open != "" && strings.EqualFold(filepath.Clean(p), filepath.Clean(open)) {
			if prog, err := pgm.OpenProgram(open); err == nil {
				s.session.Program = prog
				s.fillSampleMatrix(prog, filepath.Dir(open))
				j.note("Reloaded " + filepath.Base(open) + " with the MPC's version.")
			} else {
				log.Printf("reload %s: %v", open, err)
			}
		}
	}
	s.mu.Unlock()

	if len(res.Copied)+changed+len(res.FromMPC) > 0 && s.scanner != nil {
		go func() {
			if _, err := s.scanner.ScanWorkspace(ws); err != nil {
				log.Printf("post-get scan: %v", err)
			}
		}()
	}
	if len(res.Errors) > 0 {
		return fmt.Errorf("%s could not be copied; see the list above", plural(len(res.Errors), "file"))
	}
	return nil
}

// sendWork copies the Send set to the card, asking before it replaces any
// file changed on the MPC.
func (s *Server) sendWork(set SendSet, loadHint string) func(j *cardJob, root string) error {
	return func(j *cardJob, root string) error {
		for _, w := range set.Warnings {
			j.note(w)
		}
		rec := s.records()
		plan, err := cardsync.PlanSend(root, set.Items, rec)
		if err != nil {
			return err
		}
		if free, err := cardsync.FreeBytes(root); err == nil && free < uint64(plan.Bytes)+freeSpaceReserve { //nolint:gosec // Bytes ≥ 0
			return fmt.Errorf("the card is full: %.1f MB needed, %.1f MB free", float64(plan.Bytes)/1e6, float64(free)/1e6)
		}
		replace := false
		if len(plan.Conflicts) > 0 {
			j.mu.Lock()
			for _, it := range plan.Conflicts {
				j.conflicts = append(j.conflicts, it.CardRel)
			}
			j.state = "needs_answer"
			j.mu.Unlock()
			select {
			case replace = <-j.answer:
			case <-time.After(answerTimeout):
			}
			j.setState("running")
			if !replace {
				j.step(msgNothingSent)
				j.note(msgNothingSent)
				return nil
			}
		}
		n, errs := cardsync.ApplySend(root, plan, replace, rec)
		j.step("✓ %s copied (%d already on the card)", plural(n, "file"), len(plan.Skip))
		for _, e := range errs {
			j.note("Not copied: " + e)
		}
		if len(errs) > 0 {
			return fmt.Errorf("%s could not be copied; see the list above", plural(len(errs), "file"))
		}
		j.note(loadHint)
		return nil
	}
}

// records returns the last-sync store, or an empty in-memory one.
func (s *Server) records() cardsync.Records {
	if s.cardRecords != nil {
		return s.cardRecords
	}
	return memoryRecords{}
}

// memoryRecords keeps records in memory when the database is not there.
// Keys match without case, as cardsync.Records requires.
type memoryRecords map[string]cardsync.Record

func (m memoryRecords) Get(rel string) (cardsync.Record, bool) {
	r, ok := m[strings.ToLower(rel)]
	return r, ok
}

func (m memoryRecords) Put(rel string, r cardsync.Record) error {
	m[strings.ToLower(rel)] = r
	return nil
}

// fillSampleMatrix resolves the program's sample names into the session's
// sample matrix. The caller holds s.mu.
func (s *Server) fillSampleMatrix(prog *pgm.Program, pgmDir string) {
	s.session.Matrix.Clear()
	library := filepath.Join(s.session.WorkspacePath, "sample_library")
	for i := 0; i < 64; i++ {
		pad := prog.Pad(i)
		for j := 0; j < 4; j++ {
			if name := pad.Layer(j).GetSampleName(); name != "" {
				ref := pgm.FindSampleInDirs(name, pgmDir, library, s.session.WorkspacePath)
				s.session.Matrix.Set(i, j, &ref)
			}
		}
	}
}
