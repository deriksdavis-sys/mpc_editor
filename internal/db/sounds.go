package db

import (
	"context"
	"database/sql"
	"time"
)

// soundNamesDDL creates the sound_names table. It lives here, not in
// schema.sql, so sqlc does not generate a second SoundName type.
// kind 'sample': a WAV (sample = file name); kind 'program': a pad of a program.
const soundNamesDDL = `CREATE TABLE IF NOT EXISTS sound_names (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT NOT NULL COLLATE NOCASE,
    kind       TEXT NOT NULL CHECK(kind IN ('sample','program')),
    sample     TEXT NOT NULL DEFAULT '',
    program    TEXT NOT NULL DEFAULT '',
    pad        TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    UNIQUE(name, kind, sample, program)
)`

// createSoundNames creates the sound_names table if it does not exist.
func createSoundNames(sqlDB *sql.DB) error {
	_, err := sqlDB.Exec(soundNamesDDL)
	return err
}

// SoundName is a name the user gave to a sound, for example "snare" for
// SNR_01.WAV on pad A3 of KIT.PGM. Names persist across sessions so Claude
// can find "the snare" later. Kind is "sample" or "program".
type SoundName struct {
	ID        int64
	Name      string
	Kind      string // "sample" or "program"
	Sample    string // sample file name, "" if none
	Program   string // program file name, "" if none
	Pad       string // pad label such as "A3", "" if none
	CreatedAt time.Time
}

// AddSoundName stores n and returns its id. Adding the same name, kind,
// sample and program again (name compared without case) keeps the existing
// row, updates its pad, and returns the existing id. A kind other than
// "sample" or "program" is an error.
func AddSoundName(ctx context.Context, d DBTX, n SoundName) (int64, error) {
	created := n.CreatedAt
	if created.IsZero() {
		created = time.Now()
	}
	var id int64
	err := d.QueryRowContext(ctx,
		`INSERT INTO sound_names (name, kind, sample, program, pad, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(name, kind, sample, program) DO UPDATE SET pad = excluded.pad
		 RETURNING id`,
		n.Name, n.Kind, n.Sample, n.Program, n.Pad, created.Unix()).Scan(&id)
	return id, err
}

// ListSoundNames returns every sound name, ordered by name (without case).
func ListSoundNames(ctx context.Context, d DBTX) ([]SoundName, error) {
	return querySoundNames(ctx, d, `SELECT id, name, kind, sample, program, pad, created_at
		FROM sound_names ORDER BY name, id`)
}

// FindSoundNames returns the sound names equal to name, compared without case.
func FindSoundNames(ctx context.Context, d DBTX, name string) ([]SoundName, error) {
	return querySoundNames(ctx, d, `SELECT id, name, kind, sample, program, pad, created_at
		FROM sound_names WHERE name = ? ORDER BY id`, name)
}

func querySoundNames(ctx context.Context, d DBTX, query string, args ...any) ([]SoundName, error) {
	rows, err := d.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []SoundName
	for rows.Next() {
		var n SoundName
		var created int64
		if err := rows.Scan(&n.ID, &n.Name, &n.Kind, &n.Sample, &n.Program, &n.Pad, &created); err != nil {
			return nil, err
		}
		n.CreatedAt = time.Unix(created, 0)
		out = append(out, n)
	}
	return out, rows.Err()
}
