package server

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/maxgarvey/mpc_editor/internal/cardsync"
	"github.com/maxgarvey/mpc_editor/internal/pgm"
	"github.com/maxgarvey/mpc_editor/internal/seq"
)

// SendSet is what "Send to MPC" will send.
type SendSet struct {
	Label    string
	Items    []cardsync.Item
	Warnings []string
	// Choices maps a track's program name to the workspace programs it could
	// mean, when it is not clear which one; the user picks one (picks).
	Choices map[string][]string
}

// trackPGMNameLen is how many characters of a program name a sequence track
// stores.
const trackPGMNameLen = 15

// sendSet builds the Send set. seqPath "" means the program open in the
// editor; otherwise the sequence at seqPath and the programs its tracks
// name. picks resolves ambiguous program names (track name → program path).
// The caller holds s.mu.
func (s *Server) sendSet(seqPath string, picks map[string]string) (SendSet, error) {
	ws := s.session.WorkspacePath
	set := SendSet{Choices: map[string][]string{}}
	b := setBuilder{ws: ws, set: &set, seen: map[string]bool{}}

	var programs []string
	if seqPath == "" {
		if s.session.FilePath == "" {
			return SendSet{}, errors.New("No program is open.") //nolint:staticcheck // shown to the user as a sentence
		}
		programs = []string{s.session.FilePath}
	} else {
		seqPath = s.resolvePath(seqPath)
		rel, err := b.wsRel(seqPath)
		if err != nil {
			return SendSet{}, err
		}
		b.add(seqPath, rel)
		data, err := os.ReadFile(seqPath)
		if err != nil {
			return SendSet{}, err
		}
		sq, err := seq.Parse(data)
		if err != nil {
			return SendSet{}, fmt.Errorf("%s: %w", filepath.Base(seqPath), err)
		}
		all := workspacePrograms(ws)
		for _, name := range trackPrograms(sq) {
			path, candidates := matchProgram(name, filepath.Dir(seqPath), all)
			if path == "" && len(candidates) > 1 {
				if pick, ok := picks[name]; ok && contains(candidates, pick) {
					path = pick
				} else {
					set.Choices[name] = candidates
					continue
				}
			}
			if path == "" {
				set.Warnings = append(set.Warnings, name+" is not on the PC; the sequence is sent without it.")
				continue
			}
			programs = append(programs, path)
		}
	}

	nPrograms, nSamples := 0, 0
	for _, p := range programs {
		if !b.seen[p] {
			nPrograms++
		}
		n, err := b.addProgram(p)
		if err != nil {
			return SendSet{}, err
		}
		nSamples += n
	}

	if seqPath == "" {
		set.Label = fmt.Sprintf("%s + %s", filepath.Base(programs[0]), plural(nSamples, "sample"))
	} else {
		set.Label = fmt.Sprintf("%s + %s + %s", filepath.Base(seqPath), plural(nPrograms, "program"), plural(nSamples, "sample"))
	}
	return set, nil
}

// setBuilder adds files to a SendSet once each.
type setBuilder struct {
	ws   string
	set  *SendSet
	seen map[string]bool // card rel paths and program paths already added
}

// wsRel returns pcPath relative to the workspace, with forward slashes.
func (b *setBuilder) wsRel(pcPath string) (string, error) {
	rel, err := filepath.Rel(b.ws, pcPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("%s is not in the workspace, so it has no place on the card", filepath.Base(pcPath))
	}
	return filepath.ToSlash(rel), nil
}

// add puts pcPath on the card at cardRel, once. It reports whether it was new.
func (b *setBuilder) add(pcPath, cardRel string) bool {
	if b.seen[cardRel] {
		return false
	}
	b.seen[cardRel] = true
	b.set.Items = append(b.set.Items, cardsync.Item{PCPath: pcPath, CardRel: cardRel})
	return true
}

// addProgram adds the program and its samples (placed beside the program on
// the card, where the MPC looks for them). It returns how many samples were
// added.
func (b *setBuilder) addProgram(path string) (int, error) {
	if b.seen[path] {
		return 0, nil
	}
	b.seen[path] = true
	rel, err := b.wsRel(path)
	if err != nil {
		return 0, err
	}
	b.add(path, rel)
	prog, err := pgm.OpenProgram(path)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	pgmDir := filepath.Dir(path)
	cardDir := pathpkg.Dir(rel) // "." for a program at the workspace root
	library := filepath.Join(b.ws, "sample_library")

	count := 0
	names := map[string]bool{}
	for pad := range 64 {
		for layer := range 4 {
			name := prog.Pad(pad).Layer(layer).GetSampleName()
			if name == "" || names[name] {
				continue
			}
			names[name] = true
			ref := pgm.FindSampleInDirs(name, pgmDir, library, b.ws)
			if ref.FilePath == "" {
				b.set.Warnings = append(b.set.Warnings, fmt.Sprintf("Sample %s (program %s) is not on the PC.", name, filepath.Base(path)))
				continue
			}
			// Beside the program on the card, where the MPC looks for it.
			if b.add(ref.FilePath, pathpkg.Join(cardDir, filepath.Base(ref.FilePath))) {
				count++
			}
		}
	}
	return count, nil
}

// trackPrograms lists the distinct program names the sequence's tracks use.
func trackPrograms(sq *seq.Sequence) []string {
	var out []string
	seen := map[string]bool{}
	for _, tr := range sq.Tracks {
		name := strings.TrimSpace(tr.PGMName)
		if name == "" || strings.EqualFold(name, "OFF") || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		out = append(out, name)
	}
	return out
}

// workspacePrograms lists every .pgm under the workspace.
func workspacePrograms(ws string) []string {
	var out []string
	_ = filepath.WalkDir(ws, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), ".") && p != ws {
			return fs.SkipDir
		}
		if !d.IsDir() && strings.EqualFold(filepath.Ext(p), ".pgm") {
			out = append(out, p)
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// matchProgram finds the program a track names: its file name (no
// extension), cut to the 15 characters a track stores, equal to name, case
// ignored. A match in the sequence's own folder wins. With several matches
// elsewhere, it returns "" and the candidates.
func matchProgram(name, seqDir string, all []string) (string, []string) {
	var matches []string
	for _, p := range all {
		base := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
		if len(base) > trackPGMNameLen {
			base = base[:trackPGMNameLen]
		}
		if strings.EqualFold(base, name) {
			matches = append(matches, p)
		}
	}
	for _, p := range matches {
		if strings.EqualFold(filepath.Dir(p), seqDir) {
			return p, nil
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	return "", matches
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
