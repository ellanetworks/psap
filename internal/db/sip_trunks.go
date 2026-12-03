package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/mattn/go-sqlite3"
)

const MaxSIPTrunks = 16

type SIPTrunk struct {
	ID             int64
	Name           string
	Enabled        bool
	InboundCIDRs   []netip.Prefix
	CallbackURI    string
	CallbackNumber string
	SMSC           string
	CreatedAt      time.Time
}

const sipTrunkColumns = `id, name, enabled, inbound_cidrs, callback_uri, callback_number, smsc, created_at`

func scanSIPTrunk(row scanner) (SIPTrunk, error) {
	var (
		t       SIPTrunk
		cidrs   string
		created int64
	)

	if err := row.Scan(&t.ID, &t.Name, &t.Enabled, &cidrs, &t.CallbackURI, &t.CallbackNumber, &t.SMSC,
		&created); err != nil {
		return SIPTrunk{}, err
	}

	if err := json.Unmarshal([]byte(cidrs), &t.InboundCIDRs); err != nil {
		return SIPTrunk{}, fmt.Errorf("inbound CIDRs of SIP trunk %s: %w", t.Name, err)
	}

	t.CreatedAt = time.UnixMilli(created).UTC()

	return t, nil
}

func (d *DB) ListSIPTrunks(ctx context.Context) (_ []SIPTrunk, err error) {
	ctx, done := d.observe(ctx, "ListSIPTrunks", poolRead)
	defer done(&err)

	out := []SIPTrunk{}

	if err := each(ctx, d.reader(), `SELECT `+sipTrunkColumns+` FROM sip_trunks ORDER BY name`, func(s scanner) error {
		t, err := scanSIPTrunk(s)
		if err != nil {
			return err
		}

		out = append(out, t)

		return nil
	}); err != nil {
		return nil, fmt.Errorf("list SIP trunks: %w", err)
	}

	return out, nil
}

func (d *DB) GetSIPTrunk(ctx context.Context, name string) (_ SIPTrunk, err error) {
	ctx, done := d.observe(ctx, "GetSIPTrunk", poolRead)
	defer done(&err)

	t, err := scanSIPTrunk(d.reader().QueryRowContext(ctx, `SELECT `+sipTrunkColumns+` FROM sip_trunks WHERE name = ?`, name))
	if errors.Is(err, sql.ErrNoRows) {
		return SIPTrunk{}, ErrNotFound
	}

	if err != nil {
		return SIPTrunk{}, fmt.Errorf("get SIP trunk: %w", err)
	}

	return t, nil
}

func (d *DB) CreateSIPTrunk(ctx context.Context, t SIPTrunk) (_ SIPTrunk, err error) {
	ctx, done := d.observe(ctx, "CreateSIPTrunk", poolWrite)
	defer done(&err)

	cidrs, err := cidrsJSON(t.InboundCIDRs)
	if err != nil {
		return SIPTrunk{}, err
	}

	t.CreatedAt = time.Now().UTC().Truncate(time.Millisecond)

	return write(ctx, d, "create SIP trunk", func(tx querier) (SIPTrunk, error) {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sip_trunks`).Scan(&n); err != nil {
			return SIPTrunk{}, err
		}

		if n >= MaxSIPTrunks {
			return SIPTrunk{}, ErrTooMany
		}

		res, err := tx.ExecContext(ctx, `INSERT INTO sip_trunks (name, enabled, inbound_cidrs, callback_uri, callback_number,
			smsc, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, t.Name, t.Enabled, cidrs, t.CallbackURI, t.CallbackNumber, t.SMSC,
			t.CreatedAt.UnixMilli())
		if isConstraint(err, sqlite3.ErrConstraintUnique) {
			return SIPTrunk{}, ErrDuplicate
		}

		if err != nil {
			return SIPTrunk{}, err
		}

		t.ID, err = res.LastInsertId()

		return t, err
	})
}

func (d *DB) UpdateSIPTrunk(ctx context.Context, t SIPTrunk) (err error) {
	ctx, done := d.observe(ctx, "UpdateSIPTrunk", poolWrite)
	defer done(&err)

	cidrs, err := cidrsJSON(t.InboundCIDRs)
	if err != nil {
		return err
	}

	return d.exec(ctx, "update SIP trunk", func(tx querier) error {
		res, err := tx.ExecContext(ctx, `UPDATE sip_trunks SET enabled = ?, inbound_cidrs = ?, callback_uri = ?,
			callback_number = ?, smsc = ? WHERE name = ?`, t.Enabled, cidrs, t.CallbackURI, t.CallbackNumber, t.SMSC, t.Name)
		if err != nil {
			return err
		}

		return checkAffected(res)
	})
}

func (d *DB) DeleteSIPTrunk(ctx context.Context, name string) (err error) {
	ctx, done := d.observe(ctx, "DeleteSIPTrunk", poolWrite)
	defer done(&err)

	return d.exec(ctx, "delete SIP trunk", func(tx querier) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM sip_trunks WHERE name = ?`, name)
		if err != nil {
			return err
		}

		return checkAffected(res)
	})
}

func cidrsJSON(cidrs []netip.Prefix) (string, error) {
	if cidrs == nil {
		cidrs = []netip.Prefix{}
	}

	b, err := json.Marshal(cidrs)

	return string(b), err
}
