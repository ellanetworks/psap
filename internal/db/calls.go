package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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
	ID         int64
	CallID     string
	Direction  string
	CallbackOf *int64
	Trunk      string
	Service    string
	Callback   string
	State      string
	Locations  string
	PlacedBy   string
	AnsweredBy string
	AnsweredAt *time.Time
	EndCode    int
	CreatedAt  time.Time
	UpdatedAt  time.Time
	EndedAt    *time.Time
}

func (c Call) Live() bool {
	return c.State == CallRinging || c.State == CallCalling || c.State == CallAnswered
}

type CallFilter struct {
	After  int64
	Limit  int
	Newest bool
}

const callColumns = `id, call_id, direction, callback_of, trunk, service, callback, state, locations, placed_by,
	answered_by, answered_at, end_code, created_at, updated_at, ended_at`

func scanCall(row scanner) (Call, error) {
	var (
		c                       Call
		created, updated        int64
		ended, answered, of, ec sql.NullInt64
		by, placed              sql.NullString
	)

	if err := row.Scan(&c.ID, &c.CallID, &c.Direction, &of, &c.Trunk, &c.Service, &c.Callback, &c.State, &c.Locations,
		&placed, &by, &answered, &ec, &created, &updated, &ended); err != nil {
		return Call{}, err
	}

	if of.Valid {
		c.CallbackOf = &of.Int64
	}

	c.PlacedBy, c.AnsweredBy, c.EndCode = placed.String, by.String, int(ec.Int64)
	if answered.Valid {
		c.AnsweredAt = new(time.UnixMilli(answered.Int64).UTC())
	}

	c.CreatedAt, c.UpdatedAt = time.UnixMilli(created).UTC(), time.UnixMilli(updated).UTC()
	if ended.Valid {
		c.EndedAt = new(time.UnixMilli(ended.Int64).UTC())
	}

	return c, nil
}

func (d *DB) InsertCall(ctx context.Context, c Call) (_ Call, err error) {
	ctx, done := d.observe(ctx, "InsertCall", poolWrite)
	defer done(&err)

	now := time.Now().UTC().Truncate(time.Millisecond)
	c.State, c.CreatedAt, c.UpdatedAt, c.EndedAt = CallRinging, now, now, nil

	var placed sql.NullString

	if c.Direction == DirectionOut {
		c.State, placed = CallCalling, sql.NullString{String: c.PlacedBy, Valid: c.PlacedBy != ""}
	} else {
		c.Direction, c.CallbackOf, c.PlacedBy = DirectionIn, nil, ""
	}

	if c.Locations == "" {
		c.Locations = "[]"
	}

	return write(ctx, d, "insert call", func(tx querier) (Call, error) {
		res, err := tx.ExecContext(ctx, `INSERT INTO calls (call_id, direction, callback_of, trunk, service, callback, state,
			locations, placed_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.CallID, c.Direction,
			c.CallbackOf, c.Trunk, c.Service, c.Callback, c.State, c.Locations, placed, now.UnixMilli(), now.UnixMilli())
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
		res, err := tx.ExecContext(ctx, `UPDATE calls SET state = CASE state WHEN ? THEN ? ELSE ? END, updated_at = ?,
			ended_at = ? WHERE state IN (?, ?, ?)`, CallCalling, CallFailed, CallEnded, now, now, CallRinging, CallCalling,
			CallAnswered)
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

func (d *DB) ListCalls(ctx context.Context, f CallFilter) (_ []Call, err error) {
	ctx, done := d.observe(ctx, "ListCalls", poolRead)
	defer done(&err)

	where, args := []string{"id > ?"}, []any{f.After}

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
	Received  int
	Ringing   int
	Abandoned int
}

func (d *DB) CountCalls(ctx context.Context, since time.Time) (_ CallCounts, err error) {
	ctx, done := d.observe(ctx, "CountCalls", poolRead)
	defer done(&err)

	var c CallCounts

	if err := d.reader().QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE created_at >= ?),
		count(*) FILTER (WHERE state = ?), count(*) FILTER (WHERE state = ? AND created_at >= ?) FROM calls
		WHERE direction = ?`, since.UnixMilli(), CallRinging, CallAbandoned, since.UnixMilli(), DirectionIn).Scan(&c.Received, &c.Ringing,
		&c.Abandoned); err != nil {
		return CallCounts{}, fmt.Errorf("count calls: %w", err)
	}

	return c, nil
}

func (d *DB) DeleteCalls(ctx context.Context, before time.Time) (_ int64, err error) {
	ctx, done := d.observe(ctx, "DeleteCalls", poolWrite)
	defer done(&err)

	return write(ctx, d, "delete calls", func(tx querier) (int64, error) {
		res, err := tx.ExecContext(ctx, `DELETE FROM calls WHERE ended_at < ?`, before.UnixMilli())
		if err != nil {
			return 0, err
		}

		return res.RowsAffected()
	})
}
