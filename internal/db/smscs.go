package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/mattn/go-sqlite3"
)

const MaxSMSCs = 16

type SMSC struct {
	ID        int64
	Name      string
	Enabled   bool
	Addresses []string
	Texts     Account
	AML       *Account
	TLS       TLS
	CreatedAt time.Time
}

type Account struct {
	SystemID string
	Password string
}

type TLS struct {
	Enabled            bool
	ServerName         string
	CACertificate      string
	Certificate        string
	Key                string
	InsecureSkipVerify bool
}

const smscColumns = `id, name, enabled, addresses, texts_system_id, texts_password, aml_system_id,
	aml_password, tls, tls_server_name, tls_ca_certificate, tls_certificate, tls_key, tls_insecure_skip_verify, created_at`

func scanSMSC(row interface{ Scan(dest ...any) error }) (SMSC, error) {
	var (
		s                  SMSC
		addresses          string
		amlID, amlPassword sql.NullString
		created            int64
	)

	if err := row.Scan(&s.ID, &s.Name, &s.Enabled, &addresses, &s.Texts.SystemID,
		&s.Texts.Password, &amlID, &amlPassword, &s.TLS.Enabled, &s.TLS.ServerName, &s.TLS.CACertificate,
		&s.TLS.Certificate, &s.TLS.Key, &s.TLS.InsecureSkipVerify, &created); err != nil {
		return SMSC{}, err
	}

	if err := json.Unmarshal([]byte(addresses), &s.Addresses); err != nil {
		return SMSC{}, fmt.Errorf("addresses of SMSC %s: %w", s.Name, err)
	}

	if amlID.Valid {
		s.AML = &Account{SystemID: amlID.String, Password: amlPassword.String}
	}

	s.CreatedAt = time.UnixMilli(created).UTC()

	return s, nil
}

func (d *DB) ListSMSCs(ctx context.Context) (_ []SMSC, err error) {
	ctx, done := d.observe(ctx, "ListSMSCs", poolRead)
	defer done(&err)

	rows, err := d.reader().QueryContext(ctx, `SELECT `+smscColumns+` FROM smscs ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list SMSCs: %w", err)
	}

	defer func() { _ = rows.Close() }()

	out := []SMSC{}

	for rows.Next() {
		s, err := scanSMSC(rows)
		if err != nil {
			return nil, fmt.Errorf("list SMSCs: %w", err)
		}

		out = append(out, s)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list SMSCs: %w", err)
	}

	return out, nil
}

func (d *DB) GetSMSC(ctx context.Context, name string) (_ SMSC, err error) {
	ctx, done := d.observe(ctx, "GetSMSC", poolRead)
	defer done(&err)

	s, err := scanSMSC(d.reader().QueryRowContext(ctx, `SELECT `+smscColumns+` FROM smscs WHERE name = ?`, name))
	if errors.Is(err, sql.ErrNoRows) {
		return SMSC{}, ErrNotFound
	}

	if err != nil {
		return SMSC{}, fmt.Errorf("get SMSC: %w", err)
	}

	return s, nil
}

func (d *DB) CreateSMSC(ctx context.Context, s SMSC) (_ SMSC, err error) {
	ctx, done := d.observe(ctx, "CreateSMSC", poolWrite)
	defer done(&err)

	args, err := smscArgs(s)
	if err != nil {
		return SMSC{}, err
	}

	s.CreatedAt = time.Now().UTC().Truncate(time.Millisecond)

	return write(ctx, d, "create SMSC", func(tx querier) (SMSC, error) {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM smscs`).Scan(&n); err != nil {
			return SMSC{}, err
		}

		if n >= MaxSMSCs {
			return SMSC{}, ErrTooMany
		}

		res, err := tx.ExecContext(ctx, `INSERT INTO smscs (enabled, addresses, texts_system_id, texts_password, aml_system_id,
			aml_password, tls, tls_server_name, tls_ca_certificate, tls_certificate, tls_key, tls_insecure_skip_verify, name,
			created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			append(args, s.Name, s.CreatedAt.UnixMilli())...)
		if isConstraint(err, sqlite3.ErrConstraintUnique) {
			return SMSC{}, ErrDuplicate
		}

		if err != nil {
			return SMSC{}, err
		}

		s.ID, err = res.LastInsertId()

		return s, err
	})
}

func (d *DB) UpdateSMSC(ctx context.Context, s SMSC) (err error) {
	ctx, done := d.observe(ctx, "UpdateSMSC", poolWrite)
	defer done(&err)

	args, err := smscArgs(s)
	if err != nil {
		return err
	}

	return d.exec(ctx, "update SMSC", func(tx querier) error {
		res, err := tx.ExecContext(ctx, `UPDATE smscs SET enabled = ?, addresses = ?, texts_system_id = ?, texts_password = ?, aml_system_id = ?, aml_password = ?, tls = ?, tls_server_name = ?,
			tls_ca_certificate = ?, tls_certificate = ?, tls_key = ?, tls_insecure_skip_verify = ? WHERE name = ?`,
			append(args, s.Name)...)
		if err != nil {
			return err
		}

		return affected(res)
	})
}

func (d *DB) DeleteSMSC(ctx context.Context, name string) (err error) {
	ctx, done := d.observe(ctx, "DeleteSMSC", poolWrite)
	defer done(&err)

	return d.exec(ctx, "delete SMSC", func(tx querier) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM smscs WHERE name = ?`, name)
		if err != nil {
			return err
		}

		return affected(res)
	})
}

func smscArgs(s SMSC) ([]any, error) {
	addresses := s.Addresses
	if addresses == nil {
		addresses = []string{}
	}

	b, err := json.Marshal(addresses)
	if err != nil {
		return nil, err
	}

	var amlID, amlPassword sql.NullString
	if s.AML != nil {
		amlID = sql.NullString{String: s.AML.SystemID, Valid: true}
		amlPassword = sql.NullString{String: s.AML.Password, Valid: true}
	}

	return []any{
		s.Enabled, string(b), s.Texts.SystemID, s.Texts.Password, amlID, amlPassword, s.TLS.Enabled,
		s.TLS.ServerName, s.TLS.CACertificate, s.TLS.Certificate, s.TLS.Key, s.TLS.InsecureSkipVerify,
	}, nil
}

func affected(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}

	if n == 0 {
		return ErrNotFound
	}

	return nil
}
