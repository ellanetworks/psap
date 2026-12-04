package db

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type AuditEvent struct {
	ID        int64
	CreatedAt time.Time
	Actor     string
	Action    string
	IP        string
	Details   string
}

type AuditFilter struct {
	Actor  string
	Action string
	Start  time.Time
	End    time.Time
}

func (d *DB) InsertAuditEvent(ctx context.Context, e AuditEvent) (err error) {
	ctx, done := d.observe(ctx, "InsertAuditEvent", poolWrite)
	defer done(&err)

	return d.exec(ctx, "insert audit event", func(tx querier) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO audit_events (created_at, actor, action, ip, details) VALUES (?, ?, ?, ?, ?)`,
			e.CreatedAt.UnixMilli(), e.Actor, e.Action, e.IP, e.Details)

		return err
	})
}

func (d *DB) ListAuditEvents(ctx context.Context, f AuditFilter, page, perPage int) (_ []AuditEvent, _ int, err error) {
	ctx, done := d.observe(ctx, "ListAuditEvents", poolRead)
	defer done(&err)

	where, args := []string{"1 = 1"}, []any{}

	if f.Actor != "" {
		where, args = append(where, "actor = ? COLLATE NOCASE"), append(args, f.Actor)
	}

	if f.Action != "" {
		where, args = append(where, "action = ?"), append(args, f.Action)
	}

	if !f.Start.IsZero() {
		where, args = append(where, "created_at >= ?"), append(args, f.Start.UnixMilli())
	}

	if !f.End.IsZero() {
		where, args = append(where, "created_at < ?"), append(args, f.End.UnixMilli())
	}

	cond := strings.Join(where, " AND ")

	var total int
	if err := d.reader().QueryRowContext(ctx, `SELECT count(*) FROM audit_events WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("list audit events: %w", err)
	}

	out := []AuditEvent{}

	if err := each(ctx, d.reader(), `SELECT id, created_at, actor, action, ip, details FROM audit_events WHERE `+cond+
		` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, func(s scanner) error {
		var (
			e  AuditEvent
			at int64
		)

		if err := s.Scan(&e.ID, &at, &e.Actor, &e.Action, &e.IP, &e.Details); err != nil {
			return err
		}

		e.CreatedAt = time.UnixMilli(at).UTC()
		out = append(out, e)

		return nil
	}, append(args, perPage, (page-1)*perPage)...); err != nil {
		return nil, 0, fmt.Errorf("list audit events: %w", err)
	}

	return out, total, nil
}

const maxAuditValues = 1000

func (d *DB) ListAuditValues(ctx context.Context) (_, _ []string, err error) {
	ctx, done := d.observe(ctx, "ListAuditValues", poolRead)
	defer done(&err)

	values := func(query string) ([]string, error) {
		out := []string{}

		err := each(ctx, d.reader(), query, func(s scanner) error {
			var v string
			if err := s.Scan(&v); err != nil {
				return err
			}

			out = append(out, v)

			return nil
		}, maxAuditValues)

		return out, err
	}

	users, err := values(`SELECT DISTINCT actor FROM audit_events WHERE actor != '' ORDER BY actor COLLATE NOCASE LIMIT ?`)
	if err != nil {
		return nil, nil, fmt.Errorf("list audit users: %w", err)
	}

	actions, err := values(`SELECT DISTINCT action FROM audit_events ORDER BY action LIMIT ?`)
	if err != nil {
		return nil, nil, fmt.Errorf("list audit actions: %w", err)
	}

	return users, actions, nil
}

func (d *DB) DeleteAuditEvents(ctx context.Context, before time.Time) (_ int64, err error) {
	ctx, done := d.observe(ctx, "DeleteAuditEvents", poolWrite)
	defer done(&err)

	return write(ctx, d, "delete audit events", func(tx querier) (int64, error) {
		res, err := tx.ExecContext(ctx, `DELETE FROM audit_events WHERE created_at < ?`, before.UnixMilli())
		if err != nil {
			return 0, err
		}

		return res.RowsAffected()
	})
}

func (d *DB) GetAuditRetention(ctx context.Context) (_ int, err error) {
	ctx, done := d.observe(ctx, "GetAuditRetention", poolRead)
	defer done(&err)

	var days int
	if err := d.reader().QueryRowContext(ctx, `SELECT audit_days FROM retention WHERE id = 1`).Scan(&days); err != nil {
		return 0, fmt.Errorf("get audit retention: %w", err)
	}

	return days, nil
}

func (d *DB) UpdateAuditRetention(ctx context.Context, days int) (err error) {
	ctx, done := d.observe(ctx, "UpdateAuditRetention", poolWrite)
	defer done(&err)

	return d.exec(ctx, "update audit retention", func(tx querier) error {
		_, err := tx.ExecContext(ctx, `UPDATE retention SET audit_days = ? WHERE id = 1`, days)

		return checked(err)
	})
}
