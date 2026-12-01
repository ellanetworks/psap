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
	DirectionIn  = "in"
	DirectionOut = "out"

	TextReceived   = "received"
	TextIncomplete = "incomplete"
	TextSending    = "sending"
	TextSent       = "sent"
	TextDelivered  = "delivered"
	TextFailed     = "failed"
)

type Text struct {
	ID        int64
	Direction string
	MSISDN    string
	Number    string
	SMSC      string
	Account   string
	Encoding  string
	Body      string
	Status    string
	Error     string
	PDUs      string
	Parts     []TextPart
	CreatedAt time.Time
	UpdatedAt time.Time
}

type TextPart struct {
	Part      int
	MessageID string
	Status    string
	Error     string
}

type TextFilter struct {
	MSISDN    string
	Direction string
	Account   string
	After     int64
	Limit     int
}

type Conversation struct {
	MSISDN        string
	Number        string
	SMSC          string
	Texts         int
	LastID        int64
	LastDirection string
	LastBody      string
	LastStatus    string
	LastAt        time.Time
}

const textColumns = `id, direction, msisdn, number, smsc, account, encoding, body, status, error, pdus, created_at, updated_at`

func scanText(row interface{ Scan(dest ...any) error }) (Text, error) {
	var (
		t                Text
		created, updated int64
	)

	if err := row.Scan(&t.ID, &t.Direction, &t.MSISDN, &t.Number, &t.SMSC, &t.Account, &t.Encoding, &t.Body, &t.Status,
		&t.Error, &t.PDUs, &created, &updated); err != nil {
		return Text{}, err
	}

	t.CreatedAt, t.UpdatedAt = time.UnixMilli(created).UTC(), time.UnixMilli(updated).UTC()

	return t, nil
}

func (d *DB) InsertText(ctx context.Context, t Text) (_ Text, err error) {
	ctx, done := d.observe(ctx, "InsertText", poolWrite)
	defer done(&err)

	now := time.Now().UTC().Truncate(time.Millisecond)
	t.CreatedAt, t.UpdatedAt = now, now

	if t.PDUs == "" {
		t.PDUs = "[]"
	}

	return write(ctx, d, "insert text", func(tx querier) (Text, error) {
		res, err := tx.ExecContext(ctx, `INSERT INTO texts (direction, msisdn, number, smsc, account, encoding, body, status,
			error, pdus, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			t.Direction, t.MSISDN, t.Number, t.SMSC, t.Account, t.Encoding, t.Body, t.Status, t.Error, t.PDUs,
			now.UnixMilli(), now.UnixMilli())
		if err != nil {
			return Text{}, err
		}

		if t.ID, err = res.LastInsertId(); err != nil {
			return Text{}, err
		}

		for _, p := range t.Parts {
			if _, err := tx.ExecContext(ctx, `INSERT INTO text_parts (text_id, part, message_id, status, error)
				VALUES (?, ?, ?, ?, ?)`, t.ID, p.Part, p.MessageID, p.Status, p.Error); err != nil {
				return Text{}, err
			}
		}

		return t, nil
	})
}

func (d *DB) UpdateTextPart(ctx context.Context, id int64, p TextPart) (err error) {
	ctx, done := d.observe(ctx, "UpdateTextPart", poolWrite)
	defer done(&err)

	return d.exec(ctx, "update text part", func(tx querier) error {
		res, err := tx.ExecContext(ctx, `UPDATE text_parts SET message_id = ?, status = ?, error = ? WHERE text_id = ? AND part = ?`,
			p.MessageID, p.Status, p.Error, id, p.Part)
		if err != nil {
			return err
		}

		if err := affected(res); err != nil {
			return err
		}

		return rollUp(ctx, tx, id)
	})
}

func (d *DB) ApplyReceipt(ctx context.Context, smsc, messageID, status, reason string) (_ int64, err error) {
	ctx, done := d.observe(ctx, "ApplyReceipt", poolWrite)
	defer done(&err)

	return write(ctx, d, "apply receipt", func(tx querier) (int64, error) {
		var id int64

		err := tx.QueryRowContext(ctx, `SELECT p.text_id FROM text_parts p JOIN texts t ON t.id = p.text_id
			WHERE p.message_id = ? AND t.smsc = ? AND t.direction = 'out' ORDER BY p.text_id DESC LIMIT 1`, messageID, smsc).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}

		if err != nil {
			return 0, err
		}

		if _, err := tx.ExecContext(ctx, `UPDATE text_parts SET status = ?, error = ? WHERE text_id = ? AND message_id = ?`,
			status, reason, id, messageID); err != nil {
			return 0, err
		}

		return id, rollUp(ctx, tx, id)
	})
}

func rollUp(ctx context.Context, tx querier, id int64) error {
	var (
		total, sending, sent, delivered, failed int
		reason                                  sql.NullString
	)

	if err := tx.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE status = 'sending'),
		count(*) FILTER (WHERE status = 'sent'), count(*) FILTER (WHERE status = 'delivered'),
		count(*) FILTER (WHERE status = 'failed'), max(CASE WHEN status = 'failed' THEN error END)
		FROM text_parts WHERE text_id = ?`, id).Scan(&total, &sending, &sent, &delivered, &failed, &reason); err != nil {
		return err
	}

	status := TextSent

	switch {
	case total == 0:
		return nil
	case failed > 0:
		status = TextFailed
	case sending > 0:
		status = TextSending
	case delivered == total:
		status = TextDelivered
	}

	_, err := tx.ExecContext(ctx, `UPDATE texts SET status = ?, error = ?, updated_at = ? WHERE id = ?`,
		status, reason.String, time.Now().UTC().UnixMilli(), id)

	return err
}

func (d *DB) GetText(ctx context.Context, id int64) (_ Text, err error) {
	ctx, done := d.observe(ctx, "GetText", poolRead)
	defer done(&err)

	t, err := scanText(d.reader().QueryRowContext(ctx, `SELECT `+textColumns+` FROM texts WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Text{}, ErrNotFound
	}

	if err != nil {
		return Text{}, fmt.Errorf("get text: %w", err)
	}

	parts, err := d.textParts(ctx, []int64{id})
	if err != nil {
		return Text{}, err
	}

	t.Parts = parts[id]

	return t, nil
}

func (d *DB) ListTexts(ctx context.Context, f TextFilter) (_ []Text, err error) {
	ctx, done := d.observe(ctx, "ListTexts", poolRead)
	defer done(&err)

	where, args := []string{"id > ?"}, []any{f.After}

	for _, c := range []struct{ column, value string }{
		{"msisdn", f.MSISDN}, {"direction", f.Direction}, {"account", f.Account},
	} {
		if c.value != "" {
			where = append(where, c.column+" = ?")
			args = append(args, c.value)
		}
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 100
	}

	rows, err := d.reader().QueryContext(ctx, `SELECT `+textColumns+` FROM texts WHERE `+strings.Join(where, " AND ")+
		` ORDER BY id LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("list texts: %w", err)
	}

	defer func() { _ = rows.Close() }()

	out := []Text{}
	ids := []int64{}

	for rows.Next() {
		t, err := scanText(rows)
		if err != nil {
			return nil, fmt.Errorf("list texts: %w", err)
		}

		out = append(out, t)
		ids = append(ids, t.ID)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list texts: %w", err)
	}

	parts, err := d.textParts(ctx, ids)
	if err != nil {
		return nil, err
	}

	for i := range out {
		out[i].Parts = parts[out[i].ID]
	}

	return out, nil
}

func (d *DB) textParts(ctx context.Context, ids []int64) (map[int64][]TextPart, error) {
	out := map[int64][]TextPart{}
	if len(ids) == 0 {
		return out, nil
	}

	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}

	rows, err := d.reader().QueryContext(ctx, `SELECT text_id, part, message_id, status, error FROM text_parts
		WHERE text_id IN (?`+strings.Repeat(", ?", len(ids)-1)+`) ORDER BY text_id, part`, args...)
	if err != nil {
		return nil, fmt.Errorf("list text parts: %w", err)
	}

	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var (
			id int64
			p  TextPart
		)

		if err := rows.Scan(&id, &p.Part, &p.MessageID, &p.Status, &p.Error); err != nil {
			return nil, fmt.Errorf("list text parts: %w", err)
		}

		out[id] = append(out[id], p)
	}

	return out, rows.Err()
}

func (d *DB) LatestInboundText(ctx context.Context, msisdn string) (_ Text, err error) {
	ctx, done := d.observe(ctx, "LatestInboundText", poolRead)
	defer done(&err)

	t, err := scanText(d.reader().QueryRowContext(ctx, `SELECT `+textColumns+` FROM texts
		WHERE msisdn = ? AND direction = 'in' AND account = 'texts' ORDER BY id DESC LIMIT 1`, msisdn))
	if errors.Is(err, sql.ErrNoRows) {
		return Text{}, ErrNotFound
	}

	if err != nil {
		return Text{}, fmt.Errorf("get the latest text: %w", err)
	}

	return t, nil
}

func (d *DB) ListConversations(ctx context.Context) (_ []Conversation, err error) {
	ctx, done := d.observe(ctx, "ListConversations", poolRead)
	defer done(&err)

	rows, err := d.reader().QueryContext(ctx, `SELECT c.msisdn,
		coalesce((SELECT number FROM texts i WHERE i.msisdn = c.msisdn AND i.direction = 'in' AND i.account = 'texts'
			ORDER BY i.id DESC LIMIT 1), ''),
		l.smsc, c.n, l.id, l.direction, l.body, l.status, l.created_at
		FROM (SELECT msisdn, count(*) AS n, max(id) AS last FROM texts WHERE account = 'texts' GROUP BY msisdn) c
		JOIN texts l ON l.id = c.last
		ORDER BY l.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list conversations: %w", err)
	}

	defer func() { _ = rows.Close() }()

	out := []Conversation{}

	for rows.Next() {
		var (
			c  Conversation
			at int64
		)

		if err := rows.Scan(&c.MSISDN, &c.Number, &c.SMSC, &c.Texts, &c.LastID, &c.LastDirection, &c.LastBody, &c.LastStatus,
			&at); err != nil {
			return nil, fmt.Errorf("list conversations: %w", err)
		}

		c.LastAt = time.UnixMilli(at).UTC()
		out = append(out, c)
	}

	return out, rows.Err()
}

func (d *DB) CountTexts(ctx context.Context, since time.Time) (received, sent int, err error) {
	ctx, done := d.observe(ctx, "CountTexts", poolRead)
	defer done(&err)

	err = d.reader().QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE direction = 'in'), count(*) FILTER (WHERE direction = 'out')
		FROM texts WHERE account = 'texts' AND created_at >= ?`, since.UnixMilli()).Scan(&received, &sent)
	if err != nil {
		return 0, 0, fmt.Errorf("count texts: %w", err)
	}

	return received, sent, nil
}

func (d *DB) DeleteTexts(ctx context.Context, before time.Time) (_ int64, err error) {
	ctx, done := d.observe(ctx, "DeleteTexts", poolWrite)
	defer done(&err)

	return write(ctx, d, "delete texts", func(tx querier) (int64, error) {
		query, args := `DELETE FROM texts`, []any{}
		if !before.IsZero() {
			query, args = query+` WHERE created_at < ?`, append(args, before.UnixMilli())
		}

		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return 0, err
		}

		return res.RowsAffected()
	})
}
