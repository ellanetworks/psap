package db

import (
	"context"
	"fmt"
)

type TextRetention struct {
	MaxAgeDays int
}

type CallRetention struct {
	MaxAgeDays int
}

func (d *DB) GetTextRetention(ctx context.Context) (_ TextRetention, err error) {
	ctx, done := d.observe(ctx, "GetTextRetention", poolRead)
	defer done(&err)

	var r TextRetention

	if err := d.reader().QueryRowContext(ctx, `SELECT max_age_days FROM text_retention WHERE id = 1`).
		Scan(&r.MaxAgeDays); err != nil {
		return TextRetention{}, fmt.Errorf("get text retention: %w", err)
	}

	return r, nil
}

func (d *DB) UpdateTextRetention(ctx context.Context, r TextRetention) (err error) {
	ctx, done := d.observe(ctx, "UpdateTextRetention", poolWrite)
	defer done(&err)

	return d.exec(ctx, "update text retention", func(tx querier) error {
		_, err := tx.ExecContext(ctx, `UPDATE text_retention SET max_age_days = ? WHERE id = 1`, r.MaxAgeDays)

		return err
	})
}

func (d *DB) GetCallRetention(ctx context.Context) (_ CallRetention, err error) {
	ctx, done := d.observe(ctx, "GetCallRetention", poolRead)
	defer done(&err)

	var r CallRetention

	if err := d.reader().QueryRowContext(ctx, `SELECT max_age_days FROM call_retention WHERE id = 1`).
		Scan(&r.MaxAgeDays); err != nil {
		return CallRetention{}, fmt.Errorf("get call retention: %w", err)
	}

	return r, nil
}

func (d *DB) UpdateCallRetention(ctx context.Context, r CallRetention) (err error) {
	ctx, done := d.observe(ctx, "UpdateCallRetention", poolWrite)
	defer done(&err)

	return d.exec(ctx, "update call retention", func(tx querier) error {
		_, err := tx.ExecContext(ctx, `UPDATE call_retention SET max_age_days = ? WHERE id = 1`, r.MaxAgeDays)

		return err
	})
}
