package db

import (
	"context"
	"database/sql"
	"errors"
)

// Setting keys stored in app_settings.
const (
	KeyLowVision     = "lowvision.enabled" // "1" or "0"
	KeyLowVisionSize = "lowvision.size"    // base text size in px, as text
	KeyMIDIIn        = "midi.in"           // MIDI input device name
	KeyMIDIOut       = "midi.out"          // MIDI output device name
	KeyMIDIChannel   = "midi.channel"      // default output channel "1"–"16"
	KeySequencerLast = "sequencer.last"    // absolute path of the sequence used last
)

// GetSetting returns the value stored for key. ok is false when the key has
// never been set.
func GetSetting(ctx context.Context, d DBTX, key string) (value string, ok bool, err error) {
	err = d.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

// SetSetting stores value for key, replacing any earlier value.
func SetSetting(ctx context.Context, d DBTX, key, value string) error {
	_, err := d.ExecContext(ctx,
		`INSERT INTO app_settings (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}
