package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"syscall"

	"github.com/mattn/go-sqlite3"
	"go.opentelemetry.io/otel/trace"
)

var (
	ErrNotFound        = errors.New("not found")
	ErrDuplicate       = errors.New("duplicate")
	ErrInvalid         = errors.New("invalid")
	ErrTooMany         = errors.New("too many")
	ErrConstraintCheck = errors.New("check constraint violated")
)

type DB struct {
	writer      *sql.DB
	readers     *sql.DB
	checkpoints *checkpointer
	path        string
	metrics     metrics
	tracer      trace.Tracer
}

const readConns = 8

var migrations = []string{
	`CREATE TABLE retention (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		max_age_days INTEGER NOT NULL CHECK (max_age_days BETWEEN 1 AND 3650),
		max_calls INTEGER NOT NULL CHECK (max_calls BETWEEN 1 AND 1000000)
	);
	INSERT INTO retention VALUES (1, 7, 10000);`,
	`ALTER TABLE retention RENAME TO text_retention;
	ALTER TABLE text_retention DROP COLUMN max_calls;
	CREATE TABLE smscs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE CHECK (name != ''),
		enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
		addresses TEXT NOT NULL CHECK (json_valid(addresses) AND json_type(addresses) = 'array'
			AND json_array_length(addresses) > 0),
		texts_system_id TEXT NOT NULL CHECK (texts_system_id != ''),
		texts_password TEXT NOT NULL,
		aml_system_id TEXT CHECK (aml_system_id != ''),
		aml_password TEXT,
		tls INTEGER NOT NULL CHECK (tls IN (0, 1)),
		tls_server_name TEXT NOT NULL,
		tls_ca_certificate TEXT NOT NULL,
		tls_certificate TEXT NOT NULL,
		tls_key TEXT NOT NULL,
		tls_insecure_skip_verify INTEGER NOT NULL CHECK (tls_insecure_skip_verify IN (0, 1)),
		created_at INTEGER NOT NULL,
		CHECK ((aml_system_id IS NULL) = (aml_password IS NULL))
	);`,
	`CREATE TABLE texts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		direction TEXT NOT NULL CHECK (direction IN ('in', 'out')),
		msisdn TEXT NOT NULL CHECK (msisdn != ''),
		number TEXT NOT NULL,
		smsc TEXT NOT NULL,
		account TEXT NOT NULL CHECK (account IN ('texts', 'aml')),
		encoding TEXT NOT NULL,
		body TEXT NOT NULL,
		status TEXT NOT NULL CHECK (status IN ('received', 'incomplete', 'sending', 'sent', 'delivered', 'failed')),
		error TEXT NOT NULL,
		pdus TEXT NOT NULL CHECK (json_valid(pdus) AND json_type(pdus) = 'array'),
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
	CREATE INDEX texts_msisdn ON texts (msisdn, id);
	CREATE INDEX texts_created_at ON texts (created_at);
	CREATE TABLE text_parts (
		text_id INTEGER NOT NULL REFERENCES texts (id) ON DELETE CASCADE,
		part INTEGER NOT NULL CHECK (part > 0),
		message_id TEXT NOT NULL,
		status TEXT NOT NULL CHECK (status IN ('sending', 'sent', 'delivered', 'failed')),
		error TEXT NOT NULL,
		PRIMARY KEY (text_id, part)
	) WITHOUT ROWID;
	CREATE INDEX text_parts_message_id ON text_parts (message_id);
	UPDATE text_retention SET max_age_days = 31 WHERE max_age_days = 7;`,
	`DELETE FROM texts WHERE account = 'aml';
	ALTER TABLE texts DROP COLUMN account;
	CREATE TABLE aml_reports (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		msisdn TEXT NOT NULL CHECK (msisdn != ''),
		smsc TEXT NOT NULL,
		raw TEXT NOT NULL,
		encoding TEXT NOT NULL,
		version TEXT NOT NULL,
		latitude REAL,
		longitude REAL,
		radius INTEGER,
		time_of_positioning INTEGER,
		confidence INTEGER,
		method TEXT NOT NULL,
		imsi TEXT NOT NULL,
		imei TEXT NOT NULL,
		mcc TEXT NOT NULL,
		mnc TEXT NOT NULL,
		findings TEXT NOT NULL CHECK (json_valid(findings) AND json_type(findings) = 'array'),
		created_at INTEGER NOT NULL
	);
	CREATE INDEX aml_reports_msisdn ON aml_reports (msisdn, id);
	CREATE INDEX aml_reports_created_at ON aml_reports (created_at);`,
}

func Open(ctx context.Context, path string, opts ...Option) (*DB, error) {
	if err := restrict(path); err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	d := &DB{path: path, metrics: newMetrics(), tracer: noopTracer()}

	for _, o := range opts {
		o(d)
	}

	if err := d.openConns(ctx); err != nil {
		return nil, err
	}

	return d, nil
}

const dsnParams = "_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000&_stmt_cache_size=64"

func dsn(path string) string {
	return "file:" + (&url.URL{Path: path}).EscapedPath()
}

func (d *DB) openConns(ctx context.Context) error {
	writer, err := sql.Open("sqlite3", dsn(d.path)+"?"+dsnParams+"&_txlock=immediate")
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}

	writer.SetMaxOpenConns(1)
	writer.SetMaxIdleConns(1)

	for _, pragma := range []string{"PRAGMA wal_autocheckpoint = 0", "PRAGMA temp_store = MEMORY"} {
		if _, err := writer.ExecContext(ctx, pragma); err != nil {
			_ = writer.Close()
			return fmt.Errorf("open database: %w", err)
		}
	}

	d.writer = writer

	if err := d.migrate(ctx); err != nil {
		_ = writer.Close()
		return err
	}

	if err := checkForeignKeys(ctx, writer); err != nil {
		_ = writer.Close()
		return err
	}

	reader, err := sql.Open("sqlite3", dsn(d.path)+"?"+dsnParams+"&_query_only=1")
	if err != nil {
		_ = writer.Close()
		return fmt.Errorf("open database: %w", err)
	}

	reader.SetMaxOpenConns(readConns)
	reader.SetMaxIdleConns(readConns)

	if err := reader.PingContext(ctx); err != nil {
		_ = writer.Close()
		_ = reader.Close()

		return fmt.Errorf("open database: %w", err)
	}

	checkpoints, err := startCheckpointer(ctx, d.path, writer)
	if err != nil {
		_ = writer.Close()
		_ = reader.Close()

		return fmt.Errorf("open database: %w", err)
	}

	d.checkpoints = checkpoints
	d.readers = reader

	return nil
}

func (d *DB) reader() *sql.DB {
	return d.readers
}

func (d *DB) Ping(ctx context.Context) error {
	return d.reader().PingContext(ctx)
}

func (d *DB) Close() error {
	return errors.Join(d.checkpoints.stop(), d.writer.Close(), d.reader().Close())
}

func (d *DB) migrate(ctx context.Context) error {
	var version int
	if err := d.writer.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}

	if version > len(migrations) {
		return fmt.Errorf("schema version %d is newer than this binary supports (%d): use a newer binary, or a new database",
			version, len(migrations))
	}

	for i := version; i < len(migrations); i++ {
		if err := d.exec(ctx, fmt.Sprintf("migrate the database to %d", i+1), func(tx querier) error {
			if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
				return err
			}

			_, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1))

			return err
		}); err != nil {
			return err
		}
	}

	return nil
}

type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func write[R any](ctx context.Context, d *DB, what string, fn func(tx querier) (R, error)) (R, error) {
	var zero R

	tx, err := d.writer.BeginTx(ctx, nil)
	if err != nil {
		return zero, fmt.Errorf("%s: %w", what, err)
	}

	defer func() { _ = tx.Rollback() }()

	r, err := fn(tx)
	if err != nil {
		return zero, fmt.Errorf("%s: %w", what, constraintError(err))
	}

	if err := tx.Commit(); err != nil {
		return zero, fmt.Errorf("%s: %w", what, err)
	}

	return r, nil
}

func (d *DB) exec(ctx context.Context, what string, fn func(tx querier) error) error {
	_, err := write(ctx, d, what, func(tx querier) (struct{}, error) { return struct{}{}, fn(tx) })

	return err
}

type checkError struct {
	err error
}

func (e *checkError) Error() string { return e.err.Error() }

func (e *checkError) Unwrap() []error { return []error{ErrConstraintCheck, e.err} }

func constraintError(err error) error {
	if isConstraint(err, sqlite3.ErrConstraintCheck) {
		return &checkError{err: err}
	}

	return err
}

func checkForeignKeys(ctx context.Context, q querier) error {
	rows, err := q.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return fmt.Errorf("check foreign keys: %w", err)
	}

	defer func() { _ = rows.Close() }()

	if rows.Next() {
		var (
			table  string
			rowid  sql.NullInt64
			parent string
			fkid   int
		)

		if err := rows.Scan(&table, &rowid, &parent, &fkid); err != nil {
			return fmt.Errorf("check foreign keys: %w", err)
		}

		return fmt.Errorf("database: a row of %s references no row of %s: the database was changed outside Ella PSAP", table, parent)
	}

	return rows.Err()
}

var euid = os.Geteuid

func restrict(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600) // #nosec G304
	if err != nil {
		return err
	}

	info, err := f.Stat()
	if err == nil && owns(info) {
		err = f.Chmod(0o600)
	}

	return errors.Join(err, f.Close())
}

func owns(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)

	return !ok || int(st.Uid) == euid()
}

func isConstraint(err error, code sqlite3.ErrNoExtended) bool {
	e, ok := errors.AsType[sqlite3.Error](err)

	return ok && e.ExtendedCode == code
}
