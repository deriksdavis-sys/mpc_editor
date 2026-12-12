package cardsync

import (
	"database/sql"
	"errors"
	"log"
)

// SQLRecords keeps last-sync records in the editor's SQLite database, in the
// table card_sync. It uses database/sql directly (not sqlc).
type SQLRecords struct{ db *sql.DB }

// NewSQLRecords creates the card_sync table if needed.
func NewSQLRecords(db *sql.DB) (*SQLRecords, error) {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS card_sync (
		card_path TEXT PRIMARY KEY,
		size      INTEGER NOT NULL,
		mod_time  INTEGER NOT NULL,
		sha256    TEXT NOT NULL
	)`)
	if err != nil {
		return nil, err
	}
	return &SQLRecords{db: db}, nil
}

// Get returns the record for a card path. A read error counts as "no record",
// which makes the caller treat the file as changed (the safe side).
func (s *SQLRecords) Get(cardRel string) (Record, bool) {
	var r Record
	err := s.db.QueryRow(`SELECT size, mod_time, sha256 FROM card_sync WHERE card_path = ? COLLATE NOCASE`, cardRel).
		Scan(&r.Size, &r.ModTime, &r.SHA256)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			log.Printf("card_sync read %s: %v", cardRel, err)
		}
		return Record{}, false
	}
	return r, true
}

// Put stores or replaces the record for a card path.
// A record under the same path in another case is replaced.
func (s *SQLRecords) Put(cardRel string, r Record) error {
	if _, err := s.db.Exec(`DELETE FROM card_sync WHERE card_path = ? COLLATE NOCASE AND card_path <> ?`, cardRel, cardRel); err != nil {
		return err
	}
	_, err := s.db.Exec(`INSERT INTO card_sync (card_path, size, mod_time, sha256) VALUES (?, ?, ?, ?)
		ON CONFLICT(card_path) DO UPDATE SET size = excluded.size, mod_time = excluded.mod_time, sha256 = excluded.sha256`,
		cardRel, r.Size, r.ModTime, r.SHA256)
	return err
}
