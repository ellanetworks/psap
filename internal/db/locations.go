package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

const (
	CallerLocationAML  = "aml"
	CallerLocationCall = "call"
)

type EmergencyLocation struct {
	Location json.RawMessage
	SetBy    string
	SetAt    time.Time
}

type CallerLocation struct {
	Source   string
	ID       int64
	At       time.Time
	Location json.RawMessage
}

const callerLocation = `coalesce(
	(SELECT json_object('source', 'aml', 'id', a.id, 'at', a.created_at, 'location', json_object(
		'shape', json_object('type', CASE WHEN a.radius IS NULL THEN 'Point' ELSE 'Circle' END,
			'positions', json_array(json_object('latitude', a.latitude, 'longitude', a.longitude)), 'radius', a.radius),
		'method', a.method))
		FROM aml_reports a WHERE a.latitude IS NOT NULL AND a.longitude IS NOT NULL
		AND a.msisdn IN (SELECT ltrim(number, '+') FROM calls WHERE incident_id = i.id
			UNION SELECT ltrim(number, '+') FROM texts WHERE incident_id = i.id UNION SELECT ltrim(i.number, '+'))
		AND a.created_at >= i.created_at - 60000 AND (i.closed_at IS NULL OR a.created_at <= i.closed_at + 60000)
		ORDER BY a.id DESC LIMIT 1),
	(SELECT json_object('source', 'call', 'id', c.id, 'at', c.updated_at, 'location', json(json_extract(c.locations, '$[0]')))
		FROM calls c WHERE c.incident_id = i.id AND c.direction = 'in' AND json_array_length(c.locations) > 0
		ORDER BY c.id DESC LIMIT 1))`

func scanLocations(i *Incident, emergency, caller sql.NullString) error {
	if emergency.Valid {
		var e struct {
			Location json.RawMessage `json:"location"`
			SetBy    string          `json:"set_by"`
			SetAt    int64           `json:"set_at"`
		}

		if err := json.Unmarshal([]byte(emergency.String), &e); err != nil {
			return err
		}

		if len(e.Location) > 0 && string(e.Location) != "null" {
			i.Location = &EmergencyLocation{Location: e.Location, SetBy: e.SetBy, SetAt: time.UnixMilli(e.SetAt).UTC()}
		}
	}

	if caller.Valid {
		var c struct {
			Source   string          `json:"source"`
			ID       int64           `json:"id"`
			At       int64           `json:"at"`
			Location json.RawMessage `json:"location"`
		}

		if err := json.Unmarshal([]byte(caller.String), &c); err != nil {
			return err
		}

		i.Caller = &CallerLocation{Source: c.Source, ID: c.ID, At: time.UnixMilli(c.At).UTC(), Location: c.Location}
	}

	return nil
}

func currentLocation(ctx context.Context, tx querier, id int64) (sql.NullString, string, int64, error) {
	var (
		loc   sql.NullString
		by    string
		setAt int64
	)

	err := tx.QueryRowContext(ctx, `SELECT location, set_by, created_at FROM incident_locations WHERE incident_id = ?
		ORDER BY id DESC LIMIT 1`, id).Scan(&loc, &by, &setAt)
	if errors.Is(err, sql.ErrNoRows) {
		return sql.NullString{}, "", 0, nil
	}

	return loc, by, setAt, err
}

// NENA 57-750 section 4.3
// NENA 57-750 section 4.4
func (d *DB) SetIncidentLocation(ctx context.Context, id int64, location json.RawMessage, by string) (err error) {
	ctx, done := d.observe(ctx, "SetIncidentLocation", poolWrite)
	defer done(&err)

	now := time.Now().UnixMilli()

	next := sql.NullString{String: string(location), Valid: len(location) > 0}

	return d.exec(ctx, "set incident location", func(tx querier) error {
		if err := useIncident(ctx, tx, id, now); err != nil {
			return err
		}

		current, _, _, err := currentLocation(ctx, tx, id)
		if err != nil {
			return err
		}

		if current.Valid == next.Valid && (!next.Valid || sameJSON(current.String, next.String)) {
			return nil
		}

		_, err = tx.ExecContext(ctx, `INSERT INTO incident_locations (incident_id, location, set_by, created_at)
			VALUES (?, json(?), ?, ?)`, id, next, by, now)

		return err
	})
}

func sameJSON(a, b string) bool {
	var x, y any

	if json.Unmarshal([]byte(a), &x) != nil || json.Unmarshal([]byte(b), &y) != nil {
		return false
	}

	ja, _ := json.Marshal(x)
	jb, _ := json.Marshal(y)

	return string(ja) == string(jb)
}

func mergeLocation(ctx context.Context, tx querier, into, from int64) error {
	kept, _, _, err := currentLocation(ctx, tx, into)
	if err != nil || kept.Valid {
		return err
	}

	loc, by, setAt, err := currentLocation(ctx, tx, from)
	if err != nil || !loc.Valid {
		return err
	}

	_, err = tx.ExecContext(ctx, `INSERT INTO incident_locations (incident_id, location, set_by, created_at)
		VALUES (?, ?, ?, ?)`, into, loc, by, setAt)

	return err
}
