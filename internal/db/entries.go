package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/mattn/go-sqlite3"
)

const (
	EntryType     = "type"
	EntryLocation = "location"
	EntryClosed   = "closed"
	EntryReopened = "reopened"
	EntryMerged   = "merged"
)

type Entry struct {
	Kind      string
	Actor     string
	Value     string
	Location  json.RawMessage
	CreatedAt time.Time
}

func checked(err error) error {
	if isConstraint(err, sqlite3.ErrConstraintCheck) {
		return ErrInvalid
	}

	return err
}

// NENA 57-750 section 4.3
// NENA 57-750 section 5.1
func addEntry(ctx context.Context, tx querier, id int64, kind string, by *string, value string, now int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO incident_entries (incident_id, kind, actor, value, created_at)
		VALUES (?, ?, ?, ?, ?)`, id, kind, by, value, now)

	return err
}

// NENA-STA-020.2 section 3.2
// NENA 57-750 section 4.3
func (d *DB) SetIncidentType(ctx context.Context, id int64, code, by string) (err error) {
	ctx, done := d.observe(ctx, "SetIncidentType", poolWrite)
	defer done(&err)

	now := time.Now().UnixMilli()

	return d.exec(ctx, "set incident type", func(tx querier) error {
		if err := useIncident(ctx, tx, id, now); err != nil {
			return err
		}

		res, err := tx.ExecContext(ctx, `UPDATE incidents SET type = ? WHERE id = ? AND type IS NOT ?`, code, id, code)
		if err != nil {
			return checked(err)
		}

		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}

		return addEntry(ctx, tx, id, EntryType, &by, code, now)
	})
}

func (d *DB) ListIncidentEntries(ctx context.Context, id int64) (_ []Entry, err error) {
	ctx, done := d.observe(ctx, "ListIncidentEntries", poolRead)
	defer done(&err)

	out := []Entry{}

	if err := each(ctx, d.reader(), `SELECT kind, actor, value, NULL, created_at, 1, id FROM incident_entries
		WHERE incident_id = ?
		UNION ALL SELECT 'location', set_by, '', location, created_at, 0, id FROM incident_locations WHERE incident_id = ?
		ORDER BY 5, 6, 7`, func(s scanner) error {
		var (
			e         Entry
			actor     sql.NullString
			location  sql.NullString
			at        int64
			rank, row int64
		)

		if err := s.Scan(&e.Kind, &actor, &e.Value, &location, &at, &rank, &row); err != nil {
			return err
		}

		e.Actor, e.CreatedAt = actor.String, time.UnixMilli(at).UTC()
		if location.Valid {
			e.Location = json.RawMessage(location.String)
		}

		out = append(out, e)

		return nil
	}, id, id); err != nil {
		return nil, fmt.Errorf("list incident entries: %w", err)
	}

	return out, nil
}
