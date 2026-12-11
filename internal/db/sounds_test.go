package db

import (
	"context"
	"testing"
)

func TestAddAndFindSoundName(t *testing.T) {
	d := settingsDB(t)
	ctx := context.Background()
	id, err := AddSoundName(ctx, d, SoundName{Name: "Snare", Kind: "sample", Sample: "SNR_01.WAV", Pad: "A3"})
	if err != nil || id == 0 {
		t.Fatalf("AddSoundName = %d, %v", id, err)
	}
	got, err := FindSoundNames(ctx, d, "snare")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != id || got[0].Name != "Snare" || got[0].Sample != "SNR_01.WAV" || got[0].Pad != "A3" {
		t.Fatalf("FindSoundNames(snare) = %+v", got)
	}
	if got[0].CreatedAt.IsZero() {
		t.Error("CreatedAt not set")
	}
	if none, _ := FindSoundNames(ctx, d, "kick"); len(none) != 0 {
		t.Errorf("FindSoundNames(kick) = %+v, want none", none)
	}
}

func TestSoundNameUpsertPad(t *testing.T) {
	d := settingsDB(t)
	ctx := context.Background()
	n := SoundName{Name: "Snare", Kind: "sample", Sample: "SNR_01.WAV", Program: "KIT.PGM", Pad: "A3"}
	first, err := AddSoundName(ctx, d, n)
	if err != nil {
		t.Fatal(err)
	}
	n.Pad = "B5"
	second, err := AddSoundName(ctx, d, n)
	if err != nil {
		t.Fatal(err)
	}
	if second != first {
		t.Errorf("second add returned id %d, want existing id %d", second, first)
	}
	all, _ := ListSoundNames(ctx, d)
	if len(all) != 1 || all[0].Pad != "B5" {
		t.Fatalf("after re-add: %+v, want one row with pad B5", all)
	}
}

func TestSoundNameKindCheck(t *testing.T) {
	d := settingsDB(t)
	if _, err := AddSoundName(context.Background(), d, SoundName{Name: "Snare", Kind: "drum"}); err == nil {
		t.Error(`kind "drum" was accepted, want an error`)
	}
}

func TestListSoundNamesOrdered(t *testing.T) {
	d := settingsDB(t)
	ctx := context.Background()
	for _, name := range []string{"snare", "Bass", "kick"} {
		if _, err := AddSoundName(ctx, d, SoundName{Name: name, Kind: "program", Program: name + ".PGM"}); err != nil {
			t.Fatal(err)
		}
	}
	all, err := ListSoundNames(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, n := range all {
		names = append(names, n.Name)
	}
	if len(names) != 3 || names[0] != "Bass" || names[1] != "kick" || names[2] != "snare" {
		t.Errorf("order = %v, want [Bass kick snare] (case-insensitive)", names)
	}
}
