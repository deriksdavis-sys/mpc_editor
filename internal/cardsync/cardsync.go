// Package cardsync decides and performs the copies for "Get from MPC" and
// "Send to MPC": between the editor's workspace on the PC and the MPC's
// card, never deleting anything and never losing work on either side.
//
// Each file has a last-sync Record (size and mod time of the card file, and
// the SHA-256 of its content, at the last Get or Send). Comparing both sides
// with it tells "changed on the MPC" from "changed on the PC" without
// trusting either clock. A card file whose size and mod time still match the
// record is known to be unchanged without reading it, which matters because
// the MPC's USB link is slow.
package cardsync

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Record is the state of one card file at the last Get or Send.
type Record struct {
	Size    int64
	ModTime int64 // card file's mod time, Unix nanoseconds
	SHA256  string
}

// Records stores last-sync records, keyed by card-relative path ("A/x.wav").
type Records interface {
	Get(cardRel string) (Record, bool)
	Put(cardRel string, r Record) error
}

// Item is one file to send: where it is on the PC, and where it goes on the
// card (relative, forward slashes).
type Item struct {
	PCPath  string
	CardRel string
}

// GetResult reports what Get did. Paths in Copied and Skipped are
// card-relative; Overwritten holds PC paths; FromMPC maps a card-relative
// path to the "(from MPC)" file written beside the kept PC file.
type GetResult struct {
	Copied      []string
	Skipped     []string
	Overwritten []string
	FromMPC     map[string]string
	Errors      []string
}

// SendPlan sorts the items of a Send. Conflicts are card files changed on the
// MPC since the last sync (or with no record): they are replaced only when
// the user says yes. Bytes is the most that may be written.
type SendPlan struct {
	Copy, Replace, Skip, Conflicts []Item
	Bytes                          int64
}

// skipName reports card entries that are never copied: Windows' own folder
// and hidden (dot) files.
func skipName(name string) bool {
	return strings.HasPrefix(name, ".") || strings.EqualFold(name, "System Volume Information")
}

// Get copies new and changed files from the card at cardRoot into the
// workspace at pcRoot, following the rules in the package comment.
func Get(cardRoot, pcRoot string, rec Records) GetResult {
	res := GetResult{FromMPC: map[string]string{}}
	fail := func(rel string, err error) { res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", rel, err)) }

	_ = filepath.WalkDir(cardRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			fail(p, err)
			return nil
		}
		if p == cardRoot {
			return nil
		}
		relOS, _ := filepath.Rel(cardRoot, p)
		rel := filepath.ToSlash(relOS)
		if skipName(d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 || (!d.IsDir() && !d.Type().IsRegular()) {
			fail(rel, fmt.Errorf("not a plain file or folder, skipped"))
			return nil
		}
		if d.IsDir() {
			return nil
		}
		getOne(cardRoot, pcRoot, rel, rec, &res)
		return nil
	})
	sort.Strings(res.Copied)
	sort.Strings(res.Skipped)
	return res
}

func getOne(cardRoot, pcRoot, rel string, rec Records, res *GetResult) {
	fail := func(err error) { res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", rel, err)) }
	cardPath := filepath.Join(cardRoot, filepath.FromSlash(rel))
	pcPath := filepath.Join(pcRoot, filepath.FromSlash(rel))
	if !within(pcPath, pcRoot) {
		fail(fmt.Errorf("outside the workspace, skipped"))
		return
	}
	info, err := os.Stat(cardPath)
	if err != nil {
		fail(err)
		return
	}
	last, hasRec := rec.Get(rel)
	cardUnchanged := hasRec && last.Size == info.Size() && last.ModTime == info.ModTime().UnixNano()

	if _, err := os.Stat(pcPath); os.IsNotExist(err) {
		r, err := copyFile(cardPath, pcPath)
		if err != nil {
			fail(err)
			return
		}
		res.Copied = append(res.Copied, rel)
		putCardRecord(rec, rel, cardPath, r.SHA256, fail)
		return
	}
	if cardUnchanged {
		// Nothing new on the MPC; the PC copy is the same or newer work.
		res.Skipped = append(res.Skipped, rel)
		return
	}
	pcHash, err := hashFile(pcPath)
	if err != nil {
		fail(err)
		return
	}
	cardHash, err := hashFile(cardPath)
	if err != nil {
		fail(err)
		return
	}
	switch {
	case pcHash == cardHash:
		res.Skipped = append(res.Skipped, rel)
	case hasRec && pcHash == last.SHA256:
		if _, err := copyFile(cardPath, pcPath); err != nil {
			fail(err)
			return
		}
		res.Overwritten = append(res.Overwritten, pcPath)
	default:
		side := fromMPCName(pcPath)
		if _, err := copyFile(cardPath, side); err != nil {
			fail(err)
			return
		}
		res.FromMPC[rel] = side
	}
	putCardRecord(rec, rel, cardPath, cardHash, fail)
}

// putCardRecord stores the card file's current size and mod time with hash.
func putCardRecord(rec Records, rel, cardPath, hash string, fail func(error)) {
	info, err := os.Stat(cardPath)
	if err != nil {
		fail(err)
		return
	}
	if err := rec.Put(rel, Record{Size: info.Size(), ModTime: info.ModTime().UnixNano(), SHA256: hash}); err != nil {
		fail(err)
	}
}

// fromMPCName returns "dir/name (from MPC).ext", or "(from MPC N)" with the
// first N ≥ 2 that does not exist yet.
func fromMPCName(pcPath string) string {
	ext := filepath.Ext(pcPath)
	base := strings.TrimSuffix(pcPath, ext)
	for n := 1; ; n++ {
		tag := " (from MPC)"
		if n > 1 {
			tag = fmt.Sprintf(" (from MPC %d)", n)
		}
		p := base + tag + ext
		if _, err := os.Stat(p); os.IsNotExist(err) {
			return p
		}
	}
}

// cardPathFor checks a card-relative path and joins it to cardRoot.
func cardPathFor(cardRoot, rel string) (string, error) {
	if rel == "" || strings.Contains(rel, `\`) || strings.Contains(rel, ":") || path.IsAbs(rel) {
		return "", fmt.Errorf("card path %q is not a plain relative path", rel)
	}
	for _, part := range strings.Split(rel, "/") {
		if part == ".." || part == "." || part == "" {
			return "", fmt.Errorf("card path %q is not a plain relative path", rel)
		}
	}
	p := filepath.Join(cardRoot, filepath.FromSlash(rel))
	if !within(p, cardRoot) {
		return "", fmt.Errorf("card path %q is outside the card", rel)
	}
	return p, nil
}

// PlanSend compares each item with the card and the last-sync records.
// It writes nothing.
func PlanSend(cardRoot string, items []Item, rec Records) (SendPlan, error) {
	var p SendPlan
	for _, it := range items {
		cardPath, err := cardPathFor(cardRoot, it.CardRel)
		if err != nil {
			return SendPlan{}, err
		}
		pcInfo, err := os.Stat(it.PCPath)
		if err != nil {
			return SendPlan{}, fmt.Errorf("%s: %w", it.PCPath, err)
		}
		cardInfo, err := os.Stat(cardPath)
		if os.IsNotExist(err) {
			p.Copy = append(p.Copy, it)
			p.Bytes += pcInfo.Size()
			continue
		} else if err != nil {
			return SendPlan{}, fmt.Errorf("%s: %w", it.CardRel, err)
		}
		pcHash, err := hashFile(it.PCPath)
		if err != nil {
			return SendPlan{}, err
		}
		last, hasRec := rec.Get(it.CardRel)
		if hasRec && last.Size == cardInfo.Size() && last.ModTime == cardInfo.ModTime().UnixNano() {
			// Card file untouched on the MPC since the last sync.
			if pcHash == last.SHA256 {
				p.Skip = append(p.Skip, it)
			} else {
				p.Replace = append(p.Replace, it)
				p.Bytes += pcInfo.Size()
			}
			continue
		}
		cardHash, err := hashFile(cardPath)
		if err != nil {
			return SendPlan{}, err
		}
		if cardHash == pcHash {
			p.Skip = append(p.Skip, it)
			continue
		}
		p.Conflicts = append(p.Conflicts, it)
		p.Bytes += pcInfo.Size()
	}
	return p, nil
}

// ApplySend writes Copy and Replace, and Conflicts only when replaceConflicts
// is true. Every written file is recorded. Skip is recorded too, so the next
// sync knows the card file is in step.
func ApplySend(cardRoot string, p SendPlan, replaceConflicts bool, rec Records) (int, []string) {
	var errs []string
	copied := 0
	write := append(append([]Item{}, p.Copy...), p.Replace...)
	if replaceConflicts {
		write = append(write, p.Conflicts...)
	}
	for _, it := range write {
		fail := func(err error) { errs = append(errs, fmt.Sprintf("%s: %v", it.CardRel, err)) }
		cardPath, err := cardPathFor(cardRoot, it.CardRel)
		if err != nil {
			fail(err)
			continue
		}
		r, err := copyFile(it.PCPath, cardPath)
		if err != nil {
			fail(err)
			continue
		}
		copied++
		putCardRecord(rec, it.CardRel, cardPath, r.SHA256, fail)
	}
	for _, it := range p.Skip {
		fail := func(err error) { errs = append(errs, fmt.Sprintf("%s: %v", it.CardRel, err)) }
		cardPath, err := cardPathFor(cardRoot, it.CardRel)
		if err != nil {
			fail(err)
			continue
		}
		h, err := hashFile(it.PCPath)
		if err != nil {
			fail(err)
			continue
		}
		putCardRecord(rec, it.CardRel, cardPath, h, fail)
	}
	return copied, errs
}

// copyFile copies src to dst through a temporary file in dst's folder, so a
// failed copy never leaves a half-written file under the real name. It
// returns the content's hash.
func copyFile(src, dst string) (Record, error) {
	in, err := os.Open(src)
	if err != nil {
		return Record{}, err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return Record{}, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".cardsync-*")
	if err != nil {
		return Record{}, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), in)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), dst)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return Record{}, err
	}
	return Record{Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

func hashFile(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func hashString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// within reports whether target is base or inside it.
func within(target, base string) bool {
	rel, err := filepath.Rel(filepath.Clean(base), filepath.Clean(target))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
