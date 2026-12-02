package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

type AMLReport struct {
	ID                int64
	MSISDN            string
	SMSC              string
	Raw               string
	Encoding          string
	Version           string
	Latitude          *float64
	Longitude         *float64
	Radius            *int
	TimeOfPositioning *time.Time
	Confidence        *int
	Method            string
	IMSI              string
	IMEI              string
	MCC               string
	MNC               string
	Findings          string
	CreatedAt         time.Time
}

type AMLFilter struct {
	MSISDN string
	Since  time.Time
	Until  time.Time
	After  int64
	Limit  int
	Newest bool
}

const amlColumns = `id, msisdn, smsc, raw, encoding, version, latitude, longitude, radius, time_of_positioning,
	confidence, method, imsi, imei, mcc, mnc, findings, created_at`

func scanAMLReport(row interface{ Scan(dest ...any) error }) (AMLReport, error) {
	var (
		r            AMLReport
		lat, lng     sql.NullFloat64
		radius, conf sql.NullInt64
		top          sql.NullInt64
		created      int64
	)

	if err := row.Scan(&r.ID, &r.MSISDN, &r.SMSC, &r.Raw, &r.Encoding, &r.Version, &lat, &lng, &radius, &top,
		&conf, &r.Method, &r.IMSI, &r.IMEI, &r.MCC, &r.MNC, &r.Findings, &created); err != nil {
		return AMLReport{}, err
	}

	if lat.Valid {
		r.Latitude = &lat.Float64
	}

	if lng.Valid {
		r.Longitude = &lng.Float64
	}

	if radius.Valid {
		r.Radius = new(int(radius.Int64))
	}

	if conf.Valid {
		r.Confidence = new(int(conf.Int64))
	}

	if top.Valid {
		r.TimeOfPositioning = new(time.UnixMilli(top.Int64).UTC())
	}

	r.CreatedAt = time.UnixMilli(created).UTC()

	return r, nil
}

func (d *DB) InsertAMLReport(ctx context.Context, r AMLReport) (_ AMLReport, err error) {
	ctx, done := d.observe(ctx, "InsertAMLReport", poolWrite)
	defer done(&err)

	r.CreatedAt = time.Now().UTC().Truncate(time.Millisecond)

	if r.Findings == "" {
		r.Findings = "[]"
	}

	var top sql.NullInt64
	if r.TimeOfPositioning != nil {
		top = sql.NullInt64{Int64: r.TimeOfPositioning.UnixMilli(), Valid: true}
	}

	return write(ctx, d, "insert AML report", func(tx querier) (AMLReport, error) {
		res, err := tx.ExecContext(ctx, `INSERT INTO aml_reports (msisdn, smsc, raw, encoding, version, latitude,
			longitude, radius, time_of_positioning, confidence, method, imsi, imei, mcc, mnc, findings, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.MSISDN, r.SMSC, r.Raw, r.Encoding, r.Version, r.Latitude, r.Longitude, r.Radius, top, r.Confidence,
			r.Method, r.IMSI, r.IMEI, r.MCC, r.MNC, r.Findings, r.CreatedAt.UnixMilli())
		if err != nil {
			return AMLReport{}, err
		}

		r.ID, err = res.LastInsertId()

		return r, err
	})
}

func (d *DB) GetAMLReport(ctx context.Context, id int64) (_ AMLReport, err error) {
	ctx, done := d.observe(ctx, "GetAMLReport", poolRead)
	defer done(&err)

	r, err := scanAMLReport(d.reader().QueryRowContext(ctx, `SELECT `+amlColumns+` FROM aml_reports WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return AMLReport{}, ErrNotFound
	}

	if err != nil {
		return AMLReport{}, fmt.Errorf("get AML report: %w", err)
	}

	return r, nil
}

func (d *DB) ListAMLReports(ctx context.Context, f AMLFilter) (_ []AMLReport, err error) {
	ctx, done := d.observe(ctx, "ListAMLReports", poolRead)
	defer done(&err)

	where, args := []string{"id > ?"}, []any{f.After}
	if f.MSISDN != "" {
		where = append(where, "msisdn = ?")
		args = append(args, f.MSISDN)
	}

	if !f.Since.IsZero() {
		where = append(where, "created_at >= ?")
		args = append(args, f.Since.UnixMilli())
	}

	if !f.Until.IsZero() {
		where = append(where, "created_at <= ?")
		args = append(args, f.Until.UnixMilli())
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 100
	}

	order := "id"
	if f.Newest {
		order = "id DESC"
	}

	rows, err := d.reader().QueryContext(ctx, `SELECT `+amlColumns+` FROM aml_reports WHERE `+strings.Join(where, " AND ")+
		` ORDER BY `+order+` LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("list AML reports: %w", err)
	}

	defer func() { _ = rows.Close() }()

	out := []AMLReport{}

	for rows.Next() {
		r, err := scanAMLReport(rows)
		if err != nil {
			return nil, fmt.Errorf("list AML reports: %w", err)
		}

		out = append(out, r)
	}

	return out, rows.Err()
}
