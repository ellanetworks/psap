package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

const (
	QueueCall      = "call"
	QueueText      = "text"
	QueueAbandoned = "abandoned"
	QueueCutOff    = "cut_off"
)

type QueueItem struct {
	Kind         string
	IncidentID   int64
	IncidentURN  string
	CallID       *int64
	TextID       *int64
	Number       string
	Service      string
	Text         string
	Located      bool
	WaitingSince time.Time
}

type QueueSettings struct {
	WarningAfterSeconds int
}

// NENA-STA-020.2 section 4.1
// NENA-STA-020.2 section 5.4
func (d *DB) ListQueue(ctx context.Context) (_ []QueueItem, err error) {
	ctx, done := d.observe(ctx, "ListQueue", poolRead)
	defer done(&err)

	items := []QueueItem{}

	if err := each(ctx, d.reader(), `SELECT kind, incident_id, urn, call_id, text_id, number, service, body, located, since
		FROM (
			SELECT 'call' AS kind, i.id AS incident_id, i.urn, c.id AS call_id, NULL AS text_id, c.number,
				c.service, '' AS body, json_array_length(c.locations) > 0 AS located, c.created_at AS since
			FROM calls c JOIN incidents i ON i.id = c.incident_id
			WHERE c.state = 'ringing' AND c.direction = 'in' AND i.state = 'open'
			UNION ALL
			SELECT 'text', i.id, i.urn, NULL, t.id, t.number, t.emergency_number, t.body, 0, t.created_at
			FROM incidents i JOIN texts t ON t.id = (SELECT min(f.id) FROM texts f WHERE f.incident_id = i.id
				AND f.direction = 'in')
			WHERE i.state = 'open'
				AND NOT EXISTS (SELECT 1 FROM texts o WHERE o.incident_id = i.id AND o.direction = 'out'
					AND o.status != 'failed')
				AND NOT EXISTS (SELECT 1 FROM calls a WHERE a.incident_id = i.id AND a.answered_at IS NOT NULL)
			UNION ALL
			SELECT CASE c.state WHEN 'abandoned' THEN 'abandoned' ELSE 'cut_off' END, i.id, i.urn, c.id, NULL, c.number,
				c.service, '', json_array_length(c.locations) > 0, c.ended_at
			FROM calls c JOIN incidents i ON i.id = c.incident_id
			WHERE (c.state = 'abandoned' OR c.cut_off_at IS NOT NULL) AND c.direction = 'in' AND i.state = 'open'
				AND c.id = (SELECT max(l.id) FROM calls l WHERE l.incident_id = i.id AND l.direction = 'in'
					AND (l.state = 'abandoned' OR l.cut_off_at IS NOT NULL) AND l.number = c.number)
				AND NOT EXISTS (SELECT 1 FROM calls l WHERE l.incident_id = i.id AND l.id > c.id
					AND ltrim(l.number, '+') = ltrim(c.number, '+')
					AND (l.direction = 'out' OR l.answered_at IS NOT NULL))
				AND NOT EXISTS (SELECT 1 FROM texts o WHERE o.incident_id = i.id AND o.direction = 'out'
					AND ltrim(o.number, '+') = ltrim(c.number, '+') AND o.created_at >= c.ended_at)
		)
		ORDER BY since, kind, incident_id`, func(row scanner) error {
		var (
			it         QueueItem
			call, text sql.NullInt64
			since      int64
		)

		if err := row.Scan(&it.Kind, &it.IncidentID, &it.IncidentURN, &call, &text, &it.Number, &it.Service, &it.Text,
			&it.Located, &since); err != nil {
			return err
		}

		if call.Valid {
			it.CallID = &call.Int64
		}

		if text.Valid {
			it.TextID = &text.Int64
		}

		it.WaitingSince = time.UnixMilli(since)
		items = append(items, it)

		return nil
	}); err != nil {
		return nil, fmt.Errorf("list queue: %w", err)
	}

	return items, nil
}

func (d *DB) GetQueueSettings(ctx context.Context) (_ QueueSettings, err error) {
	ctx, done := d.observe(ctx, "GetQueueSettings", poolRead)
	defer done(&err)

	var s QueueSettings

	if err := d.reader().QueryRowContext(ctx, `SELECT warning_after_seconds FROM queue_settings WHERE id = 1`).
		Scan(&s.WarningAfterSeconds); err != nil {
		return QueueSettings{}, fmt.Errorf("get queue settings: %w", err)
	}

	return s, nil
}

func (d *DB) UpdateQueueSettings(ctx context.Context, s QueueSettings) (err error) {
	ctx, done := d.observe(ctx, "UpdateQueueSettings", poolWrite)
	defer done(&err)

	return d.exec(ctx, "update queue settings", func(tx querier) error {
		_, err := tx.ExecContext(ctx, `UPDATE queue_settings SET warning_after_seconds = ? WHERE id = 1`,
			s.WarningAfterSeconds)

		return err
	})
}
