package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/mattn/go-sqlite3"
)

const MaxNoteLength = 4000

type Note struct {
	ID         int64
	IncidentID int64
	Author     string
	Text       string
	CreatedAt  time.Time
}

// NENA 57-750 section 4.3
// NENA-REQ-001.1.2 section 2.7.7
func (d *DB) AddIncidentNote(ctx context.Context, incident int64, author, text string) (_ Note, err error) {
	ctx, done := d.observe(ctx, "AddIncidentNote", poolWrite)
	defer done(&err)

	now := time.Now().UnixMilli()

	id, err := write(ctx, d, "add incident note", func(tx querier) (int64, error) {
		var state string

		err := tx.QueryRowContext(ctx, `SELECT state FROM incidents WHERE id = ?`, incident).Scan(&state)

		switch {
		case errors.Is(err, sql.ErrNoRows):
			return 0, ErrNotFound
		case err != nil:
			return 0, err
		case state == IncidentMerged:
			return 0, ErrIncidentMerged
		}

		res, err := tx.ExecContext(ctx, `INSERT INTO incident_notes (incident_id, author, text, created_at)
			VALUES (?, ?, ?, ?)`, incident, author, text, now)
		if isConstraint(err, sqlite3.ErrConstraintCheck) {
			return 0, ErrInvalid
		}

		if err != nil {
			return 0, err
		}

		if err := touch(ctx, tx, incident, now); err != nil {
			return 0, err
		}

		return res.LastInsertId()
	})
	if err != nil {
		return Note{}, err
	}

	return Note{ID: id, IncidentID: incident, Author: author, Text: text, CreatedAt: time.UnixMilli(now).UTC()}, nil
}

func (d *DB) ListIncidentNotes(ctx context.Context, incident int64) (_ []Note, err error) {
	ctx, done := d.observe(ctx, "ListIncidentNotes", poolRead)
	defer done(&err)

	out := []Note{}

	if err := each(ctx, d.reader(), `SELECT id, incident_id, author, text, created_at FROM incident_notes
		WHERE incident_id = ? ORDER BY id`, func(s scanner) error {
		var (
			n       Note
			created int64
		)

		if err := s.Scan(&n.ID, &n.IncidentID, &n.Author, &n.Text, &created); err != nil {
			return err
		}

		n.CreatedAt = time.UnixMilli(created).UTC()
		out = append(out, n)

		return nil
	}, incident); err != nil {
		return nil, fmt.Errorf("list incident notes: %w", err)
	}

	return out, nil
}
