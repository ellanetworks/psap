package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	CallRinging    = "ringing"
	CallCalling    = "calling"
	CallAnswered   = "answered"
	CallAbandoned  = "abandoned"
	CallUnanswered = "unanswered"
	CallFailed     = "failed"
	CallEnded      = "ended"
)

type Call struct {
	ID          int64
	IncidentID  int64
	IncidentURN string
	CallID      string
	Direction   string
	CallbackOf  *int64
	Trunk       string
	Service     string
	Number      string
	State       string
	Locations   string
	PlacedBy    string
	AnsweredBy  string
	AnsweredAt  *time.Time
	EndCode     int
	CreatedAt   time.Time
	UpdatedAt   time.Time
	EndedAt     *time.Time
	CutOffBy    string
	CutOffAt    *time.Time
	EmergencyID string
	Contact     string
	CallerURIs  []string
	Reopened    bool
}

func (c Call) Live() bool {
	return c.State == CallRinging || c.State == CallCalling || c.State == CallAnswered
}

type CallFilter struct {
	IncidentID int64
	After      int64
	Limit      int
	Newest     bool
}

const callColumns = `id, incident_id, (SELECT urn FROM incidents WHERE incidents.id = calls.incident_id), call_id, direction, callback_of, trunk, service, number, state, locations, placed_by,
	answered_by, answered_at, end_code, created_at, updated_at, ended_at, cut_off_by, cut_off_at,
	coalesce(emergency_call_id, ''), coalesce(contact, ''), caller_uris`

func scanCall(row scanner) (Call, error) {
	var (
		c                   Call
		created, updated    int64
		ended, answered, ec sql.NullInt64
		of, cutAt           sql.NullInt64
		uris                string
		by, placed, cutBy   sql.NullString
	)

	if err := row.Scan(&c.ID, &c.IncidentID, &c.IncidentURN, &c.CallID, &c.Direction, &of, &c.Trunk, &c.Service, &c.Number, &c.State, &c.Locations,
		&placed, &by, &answered, &ec, &created, &updated, &ended, &cutBy, &cutAt, &c.EmergencyID, &c.Contact, &uris); err != nil {
		return Call{}, err
	}

	if of.Valid {
		c.CallbackOf = &of.Int64
	}

	if err := json.Unmarshal([]byte(uris), &c.CallerURIs); err != nil {
		return Call{}, err
	}

	c.PlacedBy, c.AnsweredBy, c.EndCode = placed.String, by.String, int(ec.Int64)
	if answered.Valid {
		c.AnsweredAt = new(time.UnixMilli(answered.Int64).UTC())
	}

	c.CutOffBy = cutBy.String
	if cutAt.Valid {
		c.CutOffAt = new(time.UnixMilli(cutAt.Int64).UTC())
	}

	c.CreatedAt, c.UpdatedAt = time.UnixMilli(created).UTC(), time.UnixMilli(updated).UTC()
	if ended.Valid {
		c.EndedAt = new(time.UnixMilli(ended.Int64).UTC())
	}

	return c, nil
}

func (d *DB) InsertCall(ctx context.Context, c Call, urns ...string) (_ Call, err error) {
	ctx, done := d.observe(ctx, "InsertCall", poolWrite)
	defer done(&err)

	now := time.Now().UTC().Truncate(time.Millisecond)
	c.State, c.CreatedAt, c.UpdatedAt, c.EndedAt = CallRinging, now, now, nil

	var placed sql.NullString

	if c.Direction == DirectionOut {
		c.State, placed = CallCalling, sql.NullString{String: c.PlacedBy, Valid: c.PlacedBy != ""}
	} else {
		c.Direction, c.PlacedBy, c.CallbackOf = DirectionIn, "", nil
	}

	if c.Locations == "" {
		c.Locations = "[]"
	}

	uris, err := json.Marshal(slices.DeleteFunc(slices.Clone(c.CallerURIs), func(s string) bool { return s == "" }))
	if err != nil {
		return Call{}, err
	}

	if string(uris) == "null" {
		uris = []byte("[]")
	}

	return write(ctx, d, "insert call", func(tx querier) (Call, error) {
		var err error

		if c.IncidentID != 0 {
			err = useIncident(ctx, tx, c.IncidentID, now.UnixMilli())
		} else {
			c.IncidentID, c.Reopened, err = openIncident(ctx, tx, urns, now.UnixMilli())
		}

		if err != nil {
			return Call{}, err
		}

		res, err := tx.ExecContext(ctx, `INSERT INTO calls (incident_id, call_id, direction, callback_of, trunk, service, number, state,
			locations, placed_by, created_at, updated_at, emergency_call_id, contact, caller_uris)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.IncidentID, c.CallID, c.Direction, c.CallbackOf, c.Trunk, c.Service, c.Number, c.State, c.Locations, placed,
			now.UnixMilli(), now.UnixMilli(), nullableString(c.EmergencyID), nullableString(c.Contact), uris)
		if err != nil {
			return Call{}, err
		}

		c.ID, err = res.LastInsertId()

		return c, err
	})
}

func (d *DB) UpdateCallLocations(ctx context.Context, id int64, locations string) (err error) {
	ctx, done := d.observe(ctx, "UpdateCallLocations", poolWrite)
	defer done(&err)

	return d.exec(ctx, "update call locations", func(tx querier) error {
		res, err := tx.ExecContext(ctx, `UPDATE calls SET locations = ?, updated_at = ? WHERE id = ?`, locations,
			time.Now().UnixMilli(), id)
		if err != nil {
			return err
		}

		return checkAffected(res)
	})
}

func (d *DB) AnswerCall(ctx context.Context, id int64, by string) (err error) {
	ctx, done := d.observe(ctx, "AnswerCall", poolWrite)
	defer done(&err)

	now := time.Now().UnixMilli()

	return d.exec(ctx, "answer call", func(tx querier) error {
		res, err := tx.ExecContext(ctx, `UPDATE calls SET state = ?, answered_by = ?, answered_at = ?, updated_at = ?
			WHERE id = ? AND state = ?`, CallAnswered, by, now, now, id, CallRinging)
		if err != nil {
			return err
		}

		return checkAffected(res)
	})
}

func (d *DB) ConnectCall(ctx context.Context, id int64) (err error) {
	ctx, done := d.observe(ctx, "ConnectCall", poolWrite)
	defer done(&err)

	now := time.Now().UnixMilli()

	return d.exec(ctx, "connect call", func(tx querier) error {
		res, err := tx.ExecContext(ctx, `UPDATE calls SET state = ?, answered_by = placed_by, answered_at = ?, updated_at = ?
			WHERE id = ? AND state = ?`, CallAnswered, now, now, id, CallCalling)
		if err != nil {
			return err
		}

		return checkAffected(res)
	})
}

func (d *DB) EndCall(ctx context.Context, id int64, state string, code int) (err error) {
	ctx, done := d.observe(ctx, "EndCall", poolWrite)
	defer done(&err)

	now := time.Now().UnixMilli()

	var ec sql.NullInt64
	if code > 0 {
		ec = sql.NullInt64{Int64: int64(code), Valid: true}
	}

	return d.exec(ctx, "end call", func(tx querier) error {
		res, err := tx.ExecContext(ctx, `UPDATE calls SET state = ?, end_code = ?, updated_at = ?, ended_at = ? WHERE id = ?
			AND state IN (?, ?, ?)`, state, ec, now, now, id, CallRinging, CallCalling, CallAnswered)
		if err != nil {
			return err
		}

		return checkAffected(res)
	})
}

func (d *DB) EndActiveCalls(ctx context.Context) (_ int64, err error) {
	ctx, done := d.observe(ctx, "EndActiveCalls", poolWrite)
	defer done(&err)

	now := time.Now().UnixMilli()

	return write(ctx, d, "end active calls", func(tx querier) (int64, error) {
		res, err := tx.ExecContext(ctx, `UPDATE calls SET state = CASE state WHEN ? THEN ? WHEN ? THEN ? ELSE ? END,
			updated_at = ?, ended_at = ? WHERE state IN (?, ?, ?)`, CallCalling, CallFailed, CallRinging, CallAbandoned,
			CallEnded, now, now, CallRinging, CallCalling, CallAnswered)
		if err != nil {
			return 0, err
		}

		return res.RowsAffected()
	})
}

func (d *DB) GetCall(ctx context.Context, id int64) (_ Call, err error) {
	ctx, done := d.observe(ctx, "GetCall", poolRead)
	defer done(&err)

	c, err := scanCall(d.reader().QueryRowContext(ctx, `SELECT `+callColumns+` FROM calls WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Call{}, ErrNotFound
	}

	if err != nil {
		return Call{}, fmt.Errorf("get call: %w", err)
	}

	return c, nil
}

func (d *DB) ListLiveCalls(ctx context.Context) (_ []Call, err error) {
	ctx, done := d.observe(ctx, "ListLiveCalls", poolRead)
	defer done(&err)

	calls := []Call{}

	if err := each(ctx, d.reader(), `SELECT `+callColumns+` FROM calls WHERE state IN ('calling', 'answered')
		ORDER BY id`, func(row scanner) error {
		c, err := scanCall(row)
		if err != nil {
			return err
		}

		calls = append(calls, c)

		return nil
	}); err != nil {
		return nil, fmt.Errorf("list live calls: %w", err)
	}

	return calls, nil
}

func (d *DB) ListCalls(ctx context.Context, f CallFilter) (_ []Call, err error) {
	ctx, done := d.observe(ctx, "ListCalls", poolRead)
	defer done(&err)

	where, args := []string{"id > ?"}, []any{f.After}

	if f.IncidentID != 0 {
		where = append(where, "incident_id = ?")
		args = append(args, f.IncidentID)
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 100
	}

	order := "id"
	if f.Newest {
		order = "id DESC"
	}

	out := []Call{}

	if err := each(ctx, d.reader(), `SELECT `+callColumns+` FROM calls WHERE `+strings.Join(where, " AND ")+` ORDER BY `+
		order+` LIMIT ?`, func(s scanner) error {
		c, err := scanCall(s)
		if err != nil {
			return err
		}

		out = append(out, c)

		return nil
	}, append(args, limit)...); err != nil {
		return nil, fmt.Errorf("list calls: %w", err)
	}

	return out, nil
}

type CallCounts struct {
	Received   int
	Ringing    int
	InProgress int
	Answered   int
	Within15s  int
	Within20s  int
	Abandoned  int
}

// NENA-STA-020.2 section 4.1
func (d *DB) CountCalls(ctx context.Context, start, end time.Time) (_ CallCounts, err error) {
	ctx, done := d.observe(ctx, "CountCalls", poolRead)
	defer done(&err)

	var c CallCounts

	if err := d.reader().QueryRowContext(ctx, `SELECT
		count(*) FILTER (WHERE direction = ?5 AND created_at >= ?1 AND created_at <= ?2),
		count(*) FILTER (WHERE direction = ?5 AND state = ?3),
		count(*) FILTER (WHERE state IN (?6, ?7)),
		count(*) FILTER (WHERE direction = ?5 AND created_at >= ?1 AND created_at <= ?2 AND answered_at IS NOT NULL),
		count(*) FILTER (WHERE direction = ?5 AND created_at >= ?1 AND created_at <= ?2 AND answered_at - created_at <= 15000),
		count(*) FILTER (WHERE direction = ?5 AND created_at >= ?1 AND created_at <= ?2 AND answered_at - created_at <= 20000),
		count(*) FILTER (WHERE direction = ?5 AND created_at >= ?1 AND created_at <= ?2 AND state = ?4)
		FROM calls`, start.UnixMilli(), end.UnixMilli(), CallRinging, CallAbandoned, DirectionIn, CallCalling,
		CallAnswered).Scan(&c.Received, &c.Ringing, &c.InProgress, &c.Answered, &c.Within15s, &c.Within20s,
		&c.Abandoned); err != nil {
		return CallCounts{}, fmt.Errorf("count calls: %w", err)
	}

	return c, nil
}

var ErrNotCutOff = errors.New("only an answered emergency call that ended can be cut off")

// NENA-STA-020.2 section 5.4.2
func (d *DB) MarkCallCutOff(ctx context.Context, id int64, by string) (err error) {
	ctx, done := d.observe(ctx, "MarkCallCutOff", poolWrite)
	defer done(&err)

	now := time.Now().UnixMilli()

	return d.exec(ctx, "mark call cut off", func(tx querier) error {
		var (
			direction, state string
			answered         sql.NullInt64
			incident         int64
		)

		err := tx.QueryRowContext(ctx, `SELECT direction, state, answered_at, incident_id FROM calls WHERE id = ?`, id).
			Scan(&direction, &state, &answered, &incident)

		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return err
		case direction != DirectionIn || state != CallEnded || !answered.Valid:
			return ErrNotCutOff
		}

		if err := useIncident(ctx, tx, incident, now); err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, `UPDATE calls SET cut_off_by = ?, cut_off_at = ?, updated_at = ? WHERE id = ?
			AND cut_off_by IS NULL`, by, now, now, id)

		return err
	})
}
