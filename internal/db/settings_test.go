package db

import (
	"context"
	"database/sql"
	"testing"
)

func settingsDB(t *testing.T) *sql.DB {
	t.Helper()
	d, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(1) // one in-memory DB per connection
	t.Cleanup(func() { _ = d.Close() })
	if err := ExecSchema(d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestSettingMissing(t *testing.T) {
	d := settingsDB(t)
	v, ok, err := GetSetting(context.Background(), d, KeyLowVisionSize)
	if err != nil || ok || v != "" {
		t.Fatalf("GetSetting(missing) = %q, %v, %v; want \"\", false, nil", v, ok, err)
	}
}

func TestSettingRoundTrip(t *testing.T) {
	d := settingsDB(t)
	ctx := context.Background()
	if err := SetSetting(ctx, d, KeyLowVisionSize, "40"); err != nil {
		t.Fatal(err)
	}
	v, ok, err := GetSetting(ctx, d, KeyLowVisionSize)
	if err != nil || !ok || v != "40" {
		t.Fatalf("GetSetting = %q, %v, %v; want \"40\", true, nil", v, ok, err)
	}
}

func TestSettingUpsert(t *testing.T) {
	d := settingsDB(t)
	ctx := context.Background()
	for _, v := range []string{"1", "0"} {
		if err := SetSetting(ctx, d, KeyLowVision, v); err != nil {
			t.Fatal(err)
		}
	}
	v, _, _ := GetSetting(ctx, d, KeyLowVision)
	if v != "0" {
		t.Fatalf("after two sets got %q, want \"0\"", v)
	}
}
