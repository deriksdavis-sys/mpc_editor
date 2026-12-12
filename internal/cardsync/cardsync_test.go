package cardsync

import (
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// memRecords is an in-memory Records for tests. Keys match without case.
type memRecords map[string]Record

func (m memRecords) Get(rel string) (Record, bool) {
	for k, r := range m {
		if strings.EqualFold(k, rel) {
			return r, true
		}
	}
	return Record{}, false
}

func (m memRecords) Put(rel string, r Record) error {
	for k := range m {
		if strings.EqualFold(k, rel) {
			delete(m, k)
		}
	}
	m[rel] = r
	return nil
}

var t0 = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// write creates root/rel with content and a fixed mod time.
func write(t *testing.T, root, rel, content string, mod time.Time) string {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mod, mod); err != nil {
		t.Fatal(err)
	}
	return p
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return string(b)
}

// synced returns the record a sync would store for content on a card file
// with mod time mod.
func synced(content string, mod time.Time) Record {
	return Record{Size: int64(len(content)), ModTime: mod.UnixNano(), SHA256: hashString(content)}
}

func TestGetCopiesNewFile(t *testing.T) {
	card, pc, rec := t.TempDir(), t.TempDir(), memRecords{}
	write(t, card, "A/x.wav", "card", t0)

	res := Get(card, pc, rec)

	if got := read(t, filepath.Join(pc, "A", "x.wav")); got != "card" {
		t.Fatalf("PC file = %q, want card", got)
	}
	if len(res.Copied) != 1 || res.Copied[0] != "A/x.wav" {
		t.Errorf("Copied = %v", res.Copied)
	}
	if r, ok := rec["A/x.wav"]; !ok || r != synced("card", t0) {
		t.Errorf("record = %+v, %v; want %+v", r, ok, synced("card", t0))
	}
}

func TestGetSkipsIdentical(t *testing.T) {
	card, pc, rec := t.TempDir(), t.TempDir(), memRecords{}
	write(t, card, "x.pgm", "same", t0)
	write(t, pc, "x.pgm", "same", t0.Add(time.Hour))

	res := Get(card, pc, rec)

	if len(res.Skipped) != 1 || len(res.Copied)+len(res.Overwritten)+len(res.FromMPC) != 0 {
		t.Errorf("result = %+v, want one skip", res)
	}
	if _, ok := rec["x.pgm"]; !ok {
		t.Error("identical file should be recorded as synced")
	}
}

func TestGetOverwritesWhenPCUnchanged(t *testing.T) {
	card, pc := t.TempDir(), t.TempDir()
	rec := memRecords{"x.seq": synced("old", t0)}
	write(t, pc, "x.seq", "old", t0)
	write(t, card, "x.seq", "new on MPC", t0.Add(time.Hour))

	res := Get(card, pc, rec)

	if got := read(t, filepath.Join(pc, "x.seq")); got != "new on MPC" {
		t.Fatalf("PC file = %q, want the card's", got)
	}
	if len(res.Overwritten) != 1 || res.Overwritten[0] != filepath.Join(pc, "x.seq") {
		t.Errorf("Overwritten = %v", res.Overwritten)
	}
	if rec["x.seq"] != synced("new on MPC", t0.Add(time.Hour)) {
		t.Errorf("record not updated: %+v", rec["x.seq"])
	}
}

func TestGetKeepsPCWhenPCChanged(t *testing.T) {
	card, pc := t.TempDir(), t.TempDir()
	rec := memRecords{"A/x.wav": synced("old", t0)}
	write(t, pc, "A/x.wav", "edited on PC", t0)
	write(t, card, "A/x.wav", "edited on MPC", t0.Add(time.Hour))

	res := Get(card, pc, rec)

	if got := read(t, filepath.Join(pc, "A", "x.wav")); got != "edited on PC" {
		t.Fatalf("PC file was overwritten: %q", got)
	}
	side := filepath.Join(pc, "A", "x (from MPC).wav")
	if got := read(t, side); got != "edited on MPC" {
		t.Fatalf("from-MPC copy = %q", got)
	}
	if res.FromMPC["A/x.wav"] != side {
		t.Errorf("FromMPC = %v", res.FromMPC)
	}
}

func TestGetNoRecordDifferentKeepsPC(t *testing.T) {
	card, pc, rec := t.TempDir(), t.TempDir(), memRecords{}
	write(t, pc, "x.wav", "pc", t0)
	write(t, card, "x.wav", "card", t0)

	res := Get(card, pc, rec)

	if read(t, filepath.Join(pc, "x.wav")) != "pc" {
		t.Fatal("PC file overwritten without a record")
	}
	if read(t, filepath.Join(pc, "x (from MPC).wav")) != "card" || len(res.FromMPC) != 1 {
		t.Errorf("from-MPC copy missing: %+v", res)
	}
}

func TestGetSkipsWhenOnlyPCChanged(t *testing.T) {
	// The card still holds what was synced last time: the PC copy is the
	// newer work, and there is nothing to bring back (no "(from MPC)" clutter).
	card, pc := t.TempDir(), t.TempDir()
	rec := memRecords{"x.pgm": synced("old", t0)}
	write(t, card, "x.pgm", "old", t0)
	write(t, pc, "x.pgm", "edited on PC", t0)

	res := Get(card, pc, rec)

	if read(t, filepath.Join(pc, "x.pgm")) != "edited on PC" || len(res.FromMPC) != 0 || len(res.Skipped) != 1 {
		t.Errorf("result = %+v", res)
	}
}

func TestGetFromMPCNameNotReused(t *testing.T) {
	card, pc, rec := t.TempDir(), t.TempDir(), memRecords{}
	write(t, pc, "x.wav", "pc", t0)
	write(t, pc, "x (from MPC).wav", "older conflict", t0)
	write(t, card, "x.wav", "card", t0)

	Get(card, pc, rec)

	if read(t, filepath.Join(pc, "x (from MPC).wav")) != "older conflict" {
		t.Error("an earlier (from MPC) file was overwritten")
	}
	if read(t, filepath.Join(pc, "x (from MPC 2).wav")) != "card" {
		t.Error("second conflict copy should be named 'x (from MPC 2).wav'")
	}
}

func TestGetSkipsSystemVolumeInformationAndDotFiles(t *testing.T) {
	card, pc, rec := t.TempDir(), t.TempDir(), memRecords{}
	write(t, card, "System Volume Information/IndexerVolumeGuid", "x", t0)
	write(t, card, ".Trashes/a", "x", t0)
	write(t, card, ".hidden.wav", "x", t0)
	write(t, card, "keep.wav", "x", t0)

	res := Get(card, pc, rec)

	if len(res.Copied) != 1 || res.Copied[0] != "keep.wav" {
		t.Errorf("Copied = %v, want only keep.wav", res.Copied)
	}
}

func TestGetNeverWritesOutsidePCRoot(t *testing.T) {
	card, pc, rec := t.TempDir(), t.TempDir(), memRecords{}
	outside := t.TempDir()
	write(t, outside, "secret.wav", "outside", t0)
	link := filepath.Join(card, "link")
	if err := os.Symlink(outside, link); err != nil {
		// Windows without admin rights: a folder junction needs none.
		if out, jerr := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); jerr != nil {
			t.Skipf("no symlink (%v) or junction (%v: %s)", err, jerr, out)
		}
	}

	res := Get(card, pc, rec)

	if _, err := os.Stat(filepath.Join(pc, "link")); !os.IsNotExist(err) {
		t.Error("a linked folder on the card was followed")
	}
	if len(res.Errors) == 0 {
		t.Error("the skipped link should be reported")
	}
}

func TestPlanSend(t *testing.T) {
	card, pc := t.TempDir(), t.TempDir()
	rec := memRecords{}
	item := func(name, pcContent string) Item {
		return Item{PCPath: write(t, pc, name, pcContent, t0), CardRel: "K/" + name}
	}
	missing := item("missing.wav", "m")
	same := item("same.wav", "s")
	write(t, card, "K/same.wav", "s", t0)
	unchangedOnCard := item("edited.pgm", "edited on PC")
	write(t, card, "K/edited.pgm", "sent before", t0)
	rec["K/edited.pgm"] = synced("sent before", t0)
	changedOnMPC := item("mpc.pgm", "pc version")
	write(t, card, "K/mpc.pgm", "changed on MPC", t0.Add(time.Hour))
	rec["K/mpc.pgm"] = synced("sent before", t0)
	noRecord := item("norec.wav", "pc")
	write(t, card, "K/norec.wav", "card", t0)

	p, err := PlanSend(card, []Item{missing, same, unchangedOnCard, changedOnMPC, noRecord}, rec)
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, got []Item, want ...Item) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s = %v, want %v", name, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s = %v, want %v", name, got, want)
			}
		}
	}
	check("Copy", p.Copy, missing)
	check("Skip", p.Skip, same)
	check("Replace", p.Replace, unchangedOnCard)
	check("Conflicts", p.Conflicts, changedOnMPC, noRecord)
	if want := int64(len("m") + len("edited on PC") + len("pc version") + len("pc")); p.Bytes != want {
		t.Errorf("Bytes = %d, want %d", p.Bytes, want)
	}
}

func TestPlanSendRefusesEscapingCardRel(t *testing.T) {
	card, pc := t.TempDir(), t.TempDir()
	src := write(t, pc, "x.wav", "x", t0)
	for _, rel := range []string{"../x.wav", "/x.wav", "A/../../x.wav", `C:\x.wav`} {
		if _, err := PlanSend(card, []Item{{PCPath: src, CardRel: rel}}, memRecords{}); err == nil {
			t.Errorf("PlanSend accepted card path %q", rel)
		}
	}
}

func conflictPlan(t *testing.T) (card string, p SendPlan, rec memRecords) {
	t.Helper()
	card, pc := t.TempDir(), t.TempDir()
	rec = memRecords{}
	write(t, card, "K/mpc.pgm", "changed on MPC", t0)
	items := []Item{
		{PCPath: write(t, pc, "new.wav", "new", t0), CardRel: "K/new.wav"},
		{PCPath: write(t, pc, "mpc.pgm", "pc version", t0), CardRel: "K/mpc.pgm"},
	}
	p, err := PlanSend(card, items, rec)
	if err != nil {
		t.Fatal(err)
	}
	return card, p, rec
}

func TestApplySendLeavesConflictsWhenNotTold(t *testing.T) {
	card, p, rec := conflictPlan(t)

	n, errs := ApplySend(card, p, false, rec)

	if n != 1 || len(errs) != 0 {
		t.Fatalf("copied %d, errs %v; want 1, none", n, errs)
	}
	if read(t, filepath.Join(card, "K", "mpc.pgm")) != "changed on MPC" {
		t.Error("a file changed on the MPC was replaced without a yes")
	}
	if read(t, filepath.Join(card, "K", "new.wav")) != "new" {
		t.Error("new file not copied")
	}
	if _, ok := rec["K/new.wav"]; !ok {
		t.Error("copied file not recorded")
	}
}

func TestApplySendReplacesConflictsWhenTold(t *testing.T) {
	card, p, rec := conflictPlan(t)

	n, errs := ApplySend(card, p, true, rec)

	if n != 2 || len(errs) != 0 {
		t.Fatalf("copied %d, errs %v; want 2, none", n, errs)
	}
	if read(t, filepath.Join(card, "K", "mpc.pgm")) != "pc version" {
		t.Error("conflict not replaced after yes")
	}
	if rec["K/mpc.pgm"].SHA256 != hashString("pc version") {
		t.Errorf("record = %+v", rec["K/mpc.pgm"])
	}
}

func TestSendThenGetRoundTripIsQuiet(t *testing.T) {
	// After a Send, the next Get must see nothing to do for those files.
	card, pc, rec := t.TempDir(), t.TempDir(), memRecords{}
	src := write(t, pc, "K/a.wav", "a", t0)
	p, err := PlanSend(card, []Item{{PCPath: src, CardRel: "K/a.wav"}}, rec)
	if err != nil {
		t.Fatal(err)
	}
	ApplySend(card, p, false, rec)

	res := Get(card, pc, rec)

	if len(res.Skipped) != 1 || len(res.Copied)+len(res.Overwritten)+len(res.FromMPC) != 0 {
		t.Errorf("Get after Send = %+v, want one skip", res)
	}
}

func TestSQLRecordsRoundTrip(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	recs, err := NewSQLRecords(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := recs.Get("A/x.wav"); ok {
		t.Fatal("empty store returned a record")
	}
	want := synced("abc", t0)
	if err := recs.Put("A/x.wav", want); err != nil {
		t.Fatal(err)
	}
	want.Size = 9
	if err := recs.Put("A/x.wav", want); err != nil {
		t.Fatal(err)
	}
	if got, ok := recs.Get("A/x.wav"); !ok || got != want {
		t.Errorf("Get = %+v, %v; want %+v", got, ok, want)
	}
}

func TestFreeBytes(t *testing.T) {
	n, err := FreeBytes(t.TempDir())
	if err != nil || n == 0 {
		t.Errorf("FreeBytes = %d, %v", n, err)
	}
}

func TestGetReportsMissingCard(t *testing.T) {
	res := Get(filepath.Join(t.TempDir(), "no-card"), t.TempDir(), memRecords{})
	if len(res.Errors) == 0 {
		t.Error("a missing card root should be reported")
	}
}

func TestGetReportsUnreadablePCFile(t *testing.T) {
	card, pc := t.TempDir(), t.TempDir()
	write(t, card, "x.wav", "card", t0)
	if err := os.MkdirAll(filepath.Join(pc, "x.wav"), 0o755); err != nil { // a folder where the file should be
		t.Fatal(err)
	}
	res := Get(card, pc, memRecords{})
	if len(res.Errors) != 1 {
		t.Errorf("Errors = %v, want one", res.Errors)
	}
}

func TestApplySendReportsWriteError(t *testing.T) {
	card, pc := t.TempDir(), t.TempDir()
	items := []Item{{PCPath: write(t, pc, "a.wav", "a", t0), CardRel: "K/a.wav"}}
	p, err := PlanSend(card, items, memRecords{})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(card, "K", "a.wav"), 0o755); err != nil { // blocks the rename
		t.Fatal(err)
	}
	n, errs := ApplySend(card, p, false, memRecords{})
	if n != 0 || len(errs) != 1 {
		t.Errorf("copied %d, errs %v; want 0 and one error", n, errs)
	}
}

func TestApplySendRecordsSkippedFiles(t *testing.T) {
	card, pc, rec := t.TempDir(), t.TempDir(), memRecords{}
	write(t, card, "K/a.wav", "same", t0)
	p, err := PlanSend(card, []Item{{PCPath: write(t, pc, "a.wav", "same", t0), CardRel: "K/a.wav"}}, rec)
	if err != nil {
		t.Fatal(err)
	}
	ApplySend(card, p, false, rec)
	if rec["K/a.wav"] != synced("same", t0) {
		t.Errorf("record = %+v", rec["K/a.wav"])
	}
}

func TestPlanSendMissingPCFile(t *testing.T) {
	if _, err := PlanSend(t.TempDir(), []Item{{PCPath: filepath.Join(t.TempDir(), "gone.wav"), CardRel: "gone.wav"}}, memRecords{}); err == nil {
		t.Error("a missing PC file should be an error")
	}
}

func TestSQLRecordsReadErrorMeansNoRecord(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	recs, err := NewSQLRecords(db)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, ok := recs.Get("x"); ok {
		t.Error("a read error must count as no record")
	}
	if err := recs.Put("x", Record{}); err == nil {
		t.Error("Put on a closed database should fail")
	}
}

// An MPC without a clock may save an edited program with the same size and
// date. Size and date alone must not count a program as unchanged.
func TestGetSeesSameSizeSameDateProgramEdit(t *testing.T) {
	card, pc := t.TempDir(), t.TempDir()
	rec := memRecords{"Kit/Kit.pgm": synced("AAAA", t0)}
	write(t, pc, "Kit/Kit.pgm", "AAAA", t0)
	write(t, card, "Kit/Kit.pgm", "BBBB", t0) // edited on the MPC: same size, same date

	res := Get(card, pc, rec)

	if got := read(t, filepath.Join(pc, "Kit", "Kit.pgm")); got != "BBBB" {
		t.Fatalf("PC file = %q, want the MPC's edit", got)
	}
	if len(res.Overwritten) != 1 {
		t.Errorf("Overwritten = %v", res.Overwritten)
	}
}

func TestPlanSendSameSizeSameDateProgramEditIsConflict(t *testing.T) {
	card, pc := t.TempDir(), t.TempDir()
	rec := memRecords{"Kit/Kit.pgm": synced("AAAA", t0)}
	write(t, card, "Kit/Kit.pgm", "BBBB", t0) // edited on the MPC: same size, same date
	pcPath := write(t, pc, "Kit/Kit.pgm", "CCCC", t0)

	p, err := PlanSend(card, []Item{{PCPath: pcPath, CardRel: "Kit/Kit.pgm"}}, rec)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Conflicts) != 1 || len(p.Replace) != 0 {
		t.Errorf("plan = %+v, want one conflict", p)
	}
}

// A PC edit made while Get copies (the editor auto-saves) must not be
// overwritten: the MPC's version goes beside it instead.
func TestGetKeepsPCEditMadeDuringCopy(t *testing.T) {
	card, pc := t.TempDir(), t.TempDir()
	rec := memRecords{"x.seq": synced("old", t0)}
	pcPath := write(t, pc, "x.seq", "old", t0)
	write(t, card, "x.seq", "new on MPC", t0.Add(time.Hour))
	beforeReplace = func(dst string) {
		if err := os.WriteFile(dst, []byte("edited on the PC meanwhile"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	defer func() { beforeReplace = nil }()

	res := Get(card, pc, rec)

	if got := read(t, pcPath); got != "edited on the PC meanwhile" {
		t.Fatalf("PC edit lost: file = %q", got)
	}
	side := filepath.Join(pc, "x (from MPC).seq")
	if got := read(t, side); got != "new on MPC" {
		t.Errorf("side file = %q", got)
	}
	if len(res.Overwritten) != 0 || res.FromMPC["x.seq"] != side {
		t.Errorf("Overwritten = %v, FromMPC = %v", res.Overwritten, res.FromMPC)
	}
}

// mpcDate is the date the MPC1000 (JJOS, no clock) writes on every file it
// saves. Seen on the real MPC on 2026-12-12: year 2185, the same on all files.
var mpcDate = time.Unix(0, 6802270473709551616)

// fakeInfo is an os.FileInfo with a chosen size and date. The MPC's date
// cannot be set on a Windows file exactly (100 ns steps), so the size+date
// check is tested directly.
type fakeInfo struct {
	os.FileInfo
	size int64
	mod  time.Time
}

func (f fakeInfo) Size() int64        { return f.size }
func (f fakeInfo) ModTime() time.Time { return f.mod }

func TestSameStatDistrustsMPCFixedDate(t *testing.T) {
	rec := Record{Size: 4, ModTime: mpcDate.UnixNano()}
	if sameStat("A/s.wav", rec, fakeInfo{size: 4, mod: mpcDate}) {
		t.Error("sameStat trusted the MPC's fixed date; an MPC edit of the same size would be missed")
	}
	rec = Record{Size: 4, ModTime: t0.UnixNano()}
	if !sameStat("A/s.wav", rec, fakeInfo{size: 4, mod: t0}) {
		t.Error("sameStat did not trust a normal PC date")
	}
}

func TestGetMPCUpperCaseSaveOverwritesUnchangedPC(t *testing.T) {
	// The MPC saves "Kit.pgm" back as "KIT.PGM". FAT ignores case, so it
	// is the same file and the record from the Send must still match.
	card, pc := t.TempDir(), t.TempDir()
	rec := memRecords{"Kit/Kit.pgm": synced("old", t0)}
	write(t, pc, "Kit/KIT.PGM", "old", t0)
	write(t, card, "Kit/KIT.PGM", "new on MPC", mpcDate)

	res := Get(card, pc, rec)

	if len(res.FromMPC) != 0 {
		t.Errorf("FromMPC = %v, want none (the PC copy was not changed)", res.FromMPC)
	}
	if got := read(t, filepath.Join(pc, "Kit/KIT.PGM")); got != "new on MPC" {
		t.Errorf("PC file = %q, want the MPC's version", got)
	}
}

func TestSQLRecordsMatchWithoutCase(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	recs, err := NewSQLRecords(db)
	if err != nil {
		t.Fatal(err)
	}
	r1, r2 := synced("one", t0), synced("two", t0)
	if err := recs.Put("Kit/Kit.pgm", r1); err != nil {
		t.Fatal(err)
	}
	if got, ok := recs.Get("KIT/KIT.PGM"); !ok || got != r1 {
		t.Errorf("Get(other case) = %+v, %v; want %+v", got, ok, r1)
	}
	if err := recs.Put("Kit/KIT.PGM", r2); err != nil {
		t.Fatal(err)
	}
	if got, ok := recs.Get("kit/kit.pgm"); !ok || got != r2 {
		t.Errorf("Get after Put(other case) = %+v, %v; want %+v", got, ok, r2)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM card_sync`).Scan(&n); err != nil || n != 1 {
		t.Errorf("rows = %d (%v), want 1", n, err)
	}
}
