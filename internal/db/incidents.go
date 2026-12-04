package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mattn/go-sqlite3"
)

const (
	IncidentOpen   = "open"
	IncidentClosed = "closed"
	IncidentMerged = "merged"
)

var (
	ErrIncidentClosed = errors.New("the incident is closed")
	ErrIncidentLive   = errors.New("the incident has a call in progress")
	ErrSameIncident   = errors.New("an incident cannot be merged into itself")
	ErrNoIncidentURN  = errors.New("no incident URN to open an incident with")
	ErrIncidentOpen   = errors.New("the incident is open")
	ErrIncidentMerged = errors.New("the incident was merged into another")
)

type Incident struct {
	ID         int64
	URN        string
	State      string
	MergedInto *int64
	MergedURN  string
	ClosedBy   string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	ClosedAt   *time.Time
	Numbers    []string
	Calls      int
	Texts      int
	Ringing    bool
	Live       bool
	LastCall   string
	LastAt     time.Time
	Location   *EmergencyLocation
	Caller     *CallerLocation
	Type       string
	Dispose    string
}

type IncidentFilter struct {
	State  string
	Start  time.Time
	End    time.Time
	Number string
	Query  string
	After  int64
	Limit  int
	Newest bool
}

const incidentColumns = `i.id, i.urn, i.state, i.merged_into,
	coalesce((SELECT m.urn FROM incidents m WHERE m.id = i.merged_into), ''), i.closed_by, i.created_at, i.updated_at, i.closed_at,
	coalesce((SELECT json_group_array(n) FROM (SELECT n FROM (
		SELECT number AS n, created_at AS t FROM calls WHERE incident_id = i.id AND number != ''
		UNION ALL SELECT number, created_at FROM texts WHERE incident_id = i.id
		UNION ALL SELECT i.number, i.created_at WHERE i.number != '')
		GROUP BY ltrim(n, '+') ORDER BY min(t))), '[]'),
	(SELECT count(*) FROM calls WHERE incident_id = i.id),
	(SELECT count(*) FROM texts WHERE incident_id = i.id),
	EXISTS (SELECT 1 FROM calls WHERE incident_id = i.id AND state = 'ringing'),
	EXISTS (SELECT 1 FROM calls WHERE incident_id = i.id AND state IN ('ringing', 'calling', 'answered')),
	coalesce((SELECT state FROM calls WHERE incident_id = i.id ORDER BY id DESC LIMIT 1), ''),
	max(i.updated_at, coalesce((SELECT max(updated_at) FROM calls WHERE incident_id = i.id), 0),
		coalesce((SELECT max(updated_at) FROM texts WHERE incident_id = i.id), 0),
		coalesce((SELECT max(created_at) FROM incident_notes WHERE incident_id = i.id), 0)),
	(SELECT json_object('location', json(location), 'set_by', set_by, 'set_at', created_at) FROM incident_locations
		WHERE incident_id = i.id ORDER BY id DESC LIMIT 1),
	` + callerLocation + `, coalesce(i.type, ''), coalesce(i.disposition, '')`

func scanIncident(row scanner) (Incident, error) {
	var (
		i                        Incident
		merged, closed           sql.NullInt64
		closedBy                 sql.NullString
		numbers                  string
		created, updated, lastAt int64
		ringing, live            bool
		emergency, caller        sql.NullString
	)

	if err := row.Scan(&i.ID, &i.URN, &i.State, &merged, &i.MergedURN, &closedBy, &created, &updated, &closed, &numbers, &i.Calls,
		&i.Texts, &ringing, &live, &i.LastCall, &lastAt, &emergency, &caller, &i.Type, &i.Dispose); err != nil {
		return Incident{}, err
	}

	if merged.Valid {
		i.MergedInto = &merged.Int64
	}

	if closed.Valid {
		i.ClosedAt = new(time.UnixMilli(closed.Int64).UTC())
	}

	i.Numbers = []string{}
	if err := json.Unmarshal([]byte(numbers), &i.Numbers); err != nil {
		return Incident{}, err
	}

	if err := scanLocations(&i, emergency, caller); err != nil {
		return Incident{}, err
	}

	i.ClosedBy, i.Ringing, i.Live = closedBy.String, ringing, live
	i.CreatedAt, i.UpdatedAt, i.LastAt = time.UnixMilli(created).UTC(), time.UnixMilli(updated).UTC(), time.UnixMilli(lastAt).UTC()

	return i, nil
}

// NENA-STA-010.3e section 4.6.20
// NENA-STA-010.3e section 4.12.3.7
func openIncident(ctx context.Context, tx querier, urns []string, now int64) (int64, bool, error) {
	for _, urn := range urns {
		if urn == "" {
			continue
		}

		var (
			id    int64
			state string
		)

		err := tx.QueryRowContext(ctx, `WITH RECURSIVE chain (id, state, merged_into, depth) AS (
				SELECT id, state, merged_into, 0 FROM incidents WHERE urn = ?
				UNION ALL SELECT i.id, i.state, i.merged_into, c.depth + 1 FROM incidents i JOIN chain c ON i.id = c.merged_into
				WHERE c.depth < 100)
			SELECT id, state FROM chain WHERE merged_into IS NULL`, urn).Scan(&id, &state)

		switch {
		case errors.Is(err, sql.ErrNoRows):
			res, err := tx.ExecContext(ctx, `INSERT INTO incidents (urn, state, number, created_at, updated_at)
				VALUES (?, ?, '', ?, ?)`, urn, IncidentOpen, now, now)
			if isConstraint(err, sqlite3.ErrConstraintUnique) {
				continue
			}

			if err != nil {
				return 0, false, err
			}

			id, err := res.LastInsertId()

			return id, false, err
		case err != nil:
			return 0, false, err
		case state == IncidentOpen:
			return id, false, touch(ctx, tx, id, now)
		}

		if err := reopen(ctx, tx, id, nil, now); err != nil {
			return 0, false, err
		}

		return id, true, nil
	}

	return 0, false, ErrNoIncidentURN
}

func useIncident(ctx context.Context, tx querier, id, now int64) error {
	var state string

	err := tx.QueryRowContext(ctx, `SELECT state FROM incidents WHERE id = ?`, id).Scan(&state)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return err
	case state != IncidentOpen:
		return ErrIncidentClosed
	}

	return touch(ctx, tx, id, now)
}

func touch(ctx context.Context, tx querier, id, now int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE incidents SET updated_at = ? WHERE id = ?`, now, id)

	return err
}

func (d *DB) CreateIncident(ctx context.Context, urn, number string) (_ Incident, err error) {
	ctx, done := d.observe(ctx, "CreateIncident", poolWrite)
	defer done(&err)

	now := time.Now().UnixMilli()

	id, err := write(ctx, d, "create incident", func(tx querier) (int64, error) {
		res, err := tx.ExecContext(ctx, `INSERT INTO incidents (urn, state, number, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?)`, urn, IncidentOpen, number, now, now)
		if isConstraint(err, sqlite3.ErrConstraintUnique) {
			return 0, ErrDuplicate
		}

		if err != nil {
			return 0, err
		}

		return res.LastInsertId()
	})
	if err != nil {
		return Incident{}, err
	}

	return d.GetIncident(ctx, id)
}

func (d *DB) GetIncident(ctx context.Context, id int64) (_ Incident, err error) {
	ctx, done := d.observe(ctx, "GetIncident", poolRead)
	defer done(&err)

	i, err := scanIncident(d.reader().QueryRowContext(ctx, `SELECT `+incidentColumns+` FROM incidents i WHERE i.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Incident{}, ErrNotFound
	}

	if err != nil {
		return Incident{}, fmt.Errorf("get incident: %w", err)
	}

	return i, nil
}

func (d *DB) GetIncidentByURN(ctx context.Context, urn string) (_ Incident, err error) {
	ctx, done := d.observe(ctx, "GetIncidentByURN", poolRead)
	defer done(&err)

	i, err := scanIncident(d.reader().QueryRowContext(ctx, `SELECT `+incidentColumns+` FROM incidents i WHERE i.urn = ?`, urn))
	if errors.Is(err, sql.ErrNoRows) {
		return Incident{}, ErrNotFound
	}

	if err != nil {
		return Incident{}, fmt.Errorf("get incident: %w", err)
	}

	return i, nil
}

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}

		return r
	}, s)
}

func (d *DB) ListIncidents(ctx context.Context, f IncidentFilter) (_ []Incident, err error) {
	ctx, done := d.observe(ctx, "ListIncidents", poolRead)
	defer done(&err)

	where, args := []string{"i.id > ?"}, []any{f.After}

	switch f.State {
	case IncidentOpen:
		where = append(where, "i.state = 'open'")
	case IncidentClosed:
		where = append(where, "i.state = 'closed'")
	case IncidentMerged:
		where = append(where, "i.state = 'merged'")
	}

	if !f.Start.IsZero() {
		where = append(where, "i.created_at >= ?")
		args = append(args, f.Start.UnixMilli())
	}

	if !f.End.IsZero() {
		where = append(where, "i.created_at <= ?")
		args = append(args, f.End.UnixMilli())
	}

	if n := digits(f.Number); n != "" {
		where = append(where, `(EXISTS (SELECT 1 FROM calls c WHERE c.incident_id = i.id AND ltrim(c.number, '+') = ?)
			OR EXISTS (SELECT 1 FROM texts t WHERE t.incident_id = i.id AND ltrim(t.number, '+') = ?)
			OR ltrim(i.number, '+') = ?)`)
		args = append(args, n, n, n)
	}

	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q) + "%"
		cond := []string{`EXISTS (SELECT 1 FROM calls c WHERE c.incident_id = i.id AND c.call_id = ?)`}

		args = append(args, q)

		n := digits(q)
		if n == "" || n != strings.TrimPrefix(q, "+") {
			cond = append(cond, `i.urn LIKE ? ESCAPE '\'`)
			args = append(args, like)
		}

		if n != "" && n == strings.TrimPrefix(q, "+") {
			numLike := "%" + n + "%"

			cond = append(cond, `EXISTS (SELECT 1 FROM calls c WHERE c.incident_id = i.id AND ltrim(c.number, '+') LIKE ?)`,
				`EXISTS (SELECT 1 FROM texts t WHERE t.incident_id = i.id AND ltrim(t.number, '+') LIKE ?)`,
				`ltrim(i.number, '+') LIKE ?`)
			args = append(args, numLike, numLike, numLike)
		}

		cond = append(cond, `i.type = ? COLLATE NOCASE`)
		args = append(args, q)

		where = append(where, "("+strings.Join(cond, " OR ")+")")
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 100
	}

	order := "i.id"
	if f.Newest {
		order = "i.id DESC"
	}

	out := []Incident{}

	if err := each(ctx, d.reader(), `SELECT `+incidentColumns+` FROM incidents i WHERE `+strings.Join(where, " AND ")+
		` ORDER BY `+order+` LIMIT ?`, func(s scanner) error {
		i, err := scanIncident(s)
		if err != nil {
			return err
		}

		out = append(out, i)

		return nil
	}, append(args, limit)...); err != nil {
		return nil, fmt.Errorf("list incidents: %w", err)
	}

	return out, nil
}

// NENA-STA-020.2 section 5.4.3
func (d *DB) CloseIncident(ctx context.Context, id int64, by, disposition, note string) (err error) {
	ctx, done := d.observe(ctx, "CloseIncident", poolWrite)
	defer done(&err)

	now := time.Now().UnixMilli()

	return d.exec(ctx, "close incident", func(tx querier) error {
		if err := useIncident(ctx, tx, id, now); err != nil {
			return err
		}

		live, err := hasLiveCall(ctx, tx, id)
		if err != nil {
			return err
		}

		if live {
			return ErrIncidentLive
		}

		if note != "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO incident_notes (incident_id, author, text, created_at)
				VALUES (?, ?, ?, ?)`, id, by, note, now); err != nil {
				return checked(err)
			}
		}

		if _, err := tx.ExecContext(ctx, `UPDATE incidents SET state = ?, closed_by = ?, closed_at = ?, disposition = ?,
			updated_at = ? WHERE id = ?`, IncidentClosed, by, now, disposition, now, id); err != nil {
			return checked(err)
		}

		return addEntry(ctx, tx, id, EntryClosed, &by, disposition, now)
	})
}

func reopen(ctx context.Context, tx querier, id int64, by *string, now int64) error {
	if _, err := tx.ExecContext(ctx, `UPDATE incidents SET state = ?, closed_by = NULL, closed_at = NULL, updated_at = ?
		WHERE id = ?`, IncidentOpen, now, id); err != nil {
		return err
	}

	return addEntry(ctx, tx, id, EntryReopened, by, "", now)
}

// NENA-STA-010.3e section 4.12.3.7
func (d *DB) ReopenIncident(ctx context.Context, id int64, by string) (err error) {
	ctx, done := d.observe(ctx, "ReopenIncident", poolWrite)
	defer done(&err)

	now := time.Now().UnixMilli()

	return d.exec(ctx, "reopen incident", func(tx querier) error {
		var state string

		err := tx.QueryRowContext(ctx, `SELECT state FROM incidents WHERE id = ?`, id).Scan(&state)

		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return err
		case state == IncidentOpen:
			return ErrIncidentOpen
		case state == IncidentMerged:
			return ErrIncidentMerged
		}

		return reopen(ctx, tx, id, &by, now)
	})
}

type IncidentTrunk struct {
	Name           string
	SMSC           string
	CallbackNumber string
}

func (d *DB) GetIncidentTrunk(ctx context.Context, id int64) (_ IncidentTrunk, err error) {
	ctx, done := d.observe(ctx, "GetIncidentTrunk", poolRead)
	defer done(&err)

	var t IncidentTrunk

	err = d.reader().QueryRowContext(ctx, `SELECT t.name, t.smsc, t.callback_number FROM calls c
		JOIN sip_trunks t ON t.name = c.trunk WHERE c.incident_id = ? AND c.direction = 'in' ORDER BY c.id DESC LIMIT 1`,
		id).Scan(&t.Name, &t.SMSC, &t.CallbackNumber)
	if err == nil {
		return t, nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return IncidentTrunk{}, fmt.Errorf("get the SIP trunk of incident %d: %w", id, err)
	}

	var n int

	err = d.reader().QueryRowContext(ctx, `SELECT count(*), coalesce(max(name), ''), coalesce(max(smsc), ''),
		coalesce(max(callback_number), '') FROM sip_trunks WHERE enabled = 1`).Scan(&n, &t.Name, &t.SMSC, &t.CallbackNumber)
	if err != nil {
		return IncidentTrunk{}, fmt.Errorf("get the SIP trunk of incident %d: %w", id, err)
	}

	if n != 1 {
		return IncidentTrunk{}, nil
	}

	return t, nil
}

func hasLiveCall(ctx context.Context, tx querier, id int64) (bool, error) {
	var live bool

	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM calls WHERE incident_id = ?
		AND state IN ('ringing', 'calling', 'answered'))`, id).Scan(&live)

	return live, err
}

// NENA-STA-010.3e section 4.6.20
// NENA-STA-010.3e section 4.12.3.7
func (d *DB) MergeIncident(ctx context.Context, id, with int64, by string) (_ int64, err error) {
	ctx, done := d.observe(ctx, "MergeIncident", poolWrite)
	defer done(&err)

	if id == with {
		return 0, ErrSameIncident
	}

	now := time.Now().UnixMilli()

	return write(ctx, d, "merge incident", func(tx querier) (int64, error) {
		for _, i := range []int64{id, with} {
			if err := useIncident(ctx, tx, i, now); err != nil {
				return 0, err
			}
		}

		var into, from int64

		if err := tx.QueryRowContext(ctx, `SELECT min(id) FILTER (WHERE rank = 1), min(id) FILTER (WHERE rank = 2)
			FROM (SELECT id, row_number() OVER (ORDER BY created_at, id) AS rank FROM incidents WHERE id IN (?, ?))`,
			id, with).Scan(&into, &from); err != nil {
			return 0, err
		}

		for _, stmt := range []string{
			`UPDATE calls SET incident_id = ? WHERE incident_id = ?`,
			`UPDATE texts SET incident_id = ? WHERE incident_id = ?`,
			`UPDATE incident_notes SET incident_id = ? WHERE incident_id = ?`,
			`UPDATE incidents SET merged_into = ? WHERE merged_into = ?`,
		} {
			if _, err := tx.ExecContext(ctx, stmt, into, from); err != nil {
				return 0, err
			}
		}

		if err := mergeLocation(ctx, tx, into, from); err != nil {
			return 0, err
		}

		var urn string

		if err := tx.QueryRowContext(ctx, `SELECT urn FROM incidents WHERE id = ?`, from).Scan(&urn); err != nil {
			return 0, err
		}

		var inherited sql.NullString

		if err := tx.QueryRowContext(ctx, `UPDATE incidents SET type = (SELECT type FROM incidents WHERE id = ?)
			WHERE id = ? AND type IS NULL AND (SELECT type FROM incidents WHERE id = ?) IS NOT NULL RETURNING type`,
			from, into, from).Scan(&inherited); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}

		if inherited.Valid {
			if err := addEntry(ctx, tx, into, EntryType, &by, inherited.String, now); err != nil {
				return 0, err
			}
		}

		if _, err := tx.ExecContext(ctx, `UPDATE incidents SET state = ?, merged_into = ?, closed_by = ?, closed_at = ?,
			updated_at = ? WHERE id = ?`, IncidentMerged, into, by, now, now, from); err != nil {
			return 0, err
		}

		return into, addEntry(ctx, tx, into, EntryMerged, &by, urn, now)
	})
}

type IncidentCounts struct {
	Open   int
	Active int
}

func (d *DB) CountIncidents(ctx context.Context) (_ IncidentCounts, err error) {
	ctx, done := d.observe(ctx, "CountIncidents", poolRead)
	defer done(&err)

	var c IncidentCounts

	if err := d.reader().QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE EXISTS (SELECT 1 FROM calls c
		WHERE c.incident_id = i.id AND c.state IN ('ringing', 'calling', 'answered'))) FROM incidents i WHERE i.state = ?`,
		IncidentOpen).Scan(&c.Open, &c.Active); err != nil {
		return IncidentCounts{}, fmt.Errorf("count incidents: %w", err)
	}

	return c, nil
}

func (d *DB) DeleteIncidents(ctx context.Context, before time.Time) (_ int64, err error) {
	ctx, done := d.observe(ctx, "DeleteIncidents", poolWrite)
	defer done(&err)

	return write(ctx, d, "delete incidents", func(tx querier) (int64, error) {
		where, args := `WHERE state = ? AND closed_at < ?`, []any{IncidentClosed, before.UnixMilli()}
		amlWhere, amlArgs := ` WHERE created_at < ?`, []any{before.UnixMilli()}

		if before.IsZero() {
			where, args = `WHERE NOT EXISTS (SELECT 1 FROM calls c WHERE c.incident_id = incidents.id
				AND c.state IN ('ringing', 'calling', 'answered'))`, nil
			amlWhere, amlArgs = "", nil
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM aml_reports`+amlWhere, amlArgs...); err != nil {
			return 0, err
		}

		res, err := tx.ExecContext(ctx, `DELETE FROM incidents `+where, args...)
		if err != nil {
			return 0, err
		}

		return res.RowsAffected()
	})
}
