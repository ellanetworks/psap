package db

import (
	"context"
	"fmt"
)

type Retention struct {
	MaxAgeDays int
}

func (d *DB) GetRetention(ctx context.Context) (_ Retention, err error) {
	ctx, done := d.observe(ctx, "GetRetention", poolRead)
	defer done(&err)

	var r Retention

	if err := d.reader().QueryRowContext(ctx, `SELECT max_age_days FROM retention WHERE id = 1`).
		Scan(&r.MaxAgeDays); err != nil {
		return Retention{}, fmt.Errorf("get retention: %w", err)
	}

	return r, nil
}

func (d *DB) UpdateRetention(ctx context.Context, r Retention) (err error) {
	ctx, done := d.observe(ctx, "UpdateRetention", poolWrite)
	defer done(&err)

	return d.exec(ctx, "update retention", func(tx querier) error {
		_, err := tx.ExecContext(ctx, `UPDATE retention SET max_age_days = ? WHERE id = 1`, r.MaxAgeDays)

		return err
	})
}
