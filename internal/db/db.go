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
	ErrNotFound          = errors.New("not found")
	ErrDuplicate         = errors.New("duplicate")
	ErrInvalid           = errors.New("invalid")
	ErrTooMany           = errors.New("too many")
	ErrConstraintCheck   = errors.New("check constraint violated")
	ErrLastPasswordAdmin = errors.New("the last admin with a password")
	ErrTooManyUsers      = errors.New("too many users")
	ErrNoPassword        = errors.New("the user has no password")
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
		max_age_days INTEGER NOT NULL CHECK (max_age_days BETWEEN 1 AND 3650)
	);
	INSERT INTO retention VALUES (1, 31);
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
	);
	CREATE TABLE incidents (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		urn TEXT NOT NULL UNIQUE COLLATE NOCASE CHECK (urn LIKE 'urn:emergency:uid:incidentid:%'),
		state TEXT NOT NULL CHECK (state IN ('open', 'closed', 'merged')),
		merged_into INTEGER REFERENCES incidents (id) ON DELETE CASCADE,
		number TEXT NOT NULL,
		closed_by TEXT,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL,
		closed_at INTEGER,
		CHECK ((state = 'open') = (closed_at IS NULL)),
		CHECK ((closed_at IS NULL) = (closed_by IS NULL)),
		CHECK ((state = 'merged') = (merged_into IS NOT NULL)),
		CHECK (merged_into IS NULL OR merged_into != id)
	);
	CREATE INDEX incidents_state ON incidents (state, id);
	CREATE INDEX incidents_closed_at ON incidents (closed_at);
	CREATE INDEX incidents_merged_into ON incidents (merged_into);
	CREATE TABLE texts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		incident_id INTEGER NOT NULL REFERENCES incidents (id) ON DELETE CASCADE,
		direction TEXT NOT NULL CHECK (direction IN ('in', 'out')),
		number TEXT NOT NULL CHECK (number != ''),
		emergency_number TEXT NOT NULL,
		smsc TEXT NOT NULL,
		encoding TEXT NOT NULL,
		body TEXT NOT NULL,
		status TEXT NOT NULL CHECK (status IN ('received', 'incomplete', 'sending', 'sent', 'delivered', 'failed')),
		error TEXT NOT NULL,
		pdus TEXT NOT NULL CHECK (json_valid(pdus) AND json_type(pdus) = 'array'),
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
	CREATE INDEX texts_incident_id ON texts (incident_id, id);
	CREATE INDEX texts_number ON texts (number, id);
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
	CREATE INDEX aml_reports_created_at ON aml_reports (created_at);
	CREATE TABLE users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		email TEXT NOT NULL UNIQUE COLLATE NOCASE,
		role_id INTEGER NOT NULL CHECK (role_id IN (1, 2)),
		password_hash TEXT CHECK (password_hash != '')
	);
	CREATE TABLE user_identities (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		issuer TEXT NOT NULL CHECK (issuer != ''),
		subject TEXT NOT NULL CHECK (length(CAST(subject AS BLOB)) BETWEEN 1 AND 255),
		email TEXT NOT NULL,
		created_at INTEGER NOT NULL,
		last_login_at INTEGER NOT NULL,
		UNIQUE (issuer, subject),
		UNIQUE (user_id, issuer)
	);
	CREATE TABLE sessions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		token_hash BLOB NOT NULL UNIQUE,
		method TEXT NOT NULL CHECK (method IN ('password', 'oidc')),
		identity_id INTEGER REFERENCES user_identities (id) ON DELETE CASCADE,
		created_at INTEGER NOT NULL,
		expires_at INTEGER NOT NULL,
		CHECK ((method = 'oidc') = (identity_id IS NOT NULL))
	);
	CREATE INDEX sessions_user_id ON sessions (user_id, created_at);
	CREATE INDEX sessions_expires_at ON sessions (expires_at);
	CREATE INDEX sessions_identity_id ON sessions (identity_id);
	CREATE TABLE api_tokens (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		token_id TEXT NOT NULL UNIQUE,
		name TEXT NOT NULL,
		token_hash BLOB NOT NULL,
		user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		created_at INTEGER NOT NULL,
		expires_at INTEGER,
		last_used_at INTEGER,
		UNIQUE (user_id, name)
	);
	CREATE TABLE jwt_secret (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		secret BLOB NOT NULL CHECK (length(secret) >= 32)
	);
	CREATE TABLE oidc (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
		external_url TEXT NOT NULL,
		issuer TEXT NOT NULL,
		client_id TEXT NOT NULL,
		client_secret TEXT NOT NULL,
		display_name TEXT NOT NULL,
		scopes TEXT NOT NULL,
		session_lifetime INTEGER NOT NULL CHECK (session_lifetime > 0),
		trust_unverified_email INTEGER NOT NULL CHECK (trust_unverified_email IN (0, 1)),
		ca_certificate TEXT NOT NULL,
		groups_claim TEXT NOT NULL,
		CHECK (enabled = 0 OR external_url != '' AND issuer != '' AND client_id != '' AND display_name != ''
			AND scopes != '')
	);
	INSERT INTO oidc VALUES (1, 0, '', '', '', '', '', 'openid email profile', 86400000000000, 0, '', '');
	CREATE TABLE oidc_group_roles (
		position INTEGER PRIMARY KEY CHECK (position > 0),
		group_name TEXT NOT NULL UNIQUE CHECK (group_name != ''),
		role_id INTEGER NOT NULL CHECK (role_id IN (1, 2))
	);
	CREATE TABLE oidc_cookie_key (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		key BLOB NOT NULL CHECK (length(key) >= 32)
	);
	CREATE TABLE oidc_used_states (
		state_hash BLOB PRIMARY KEY CHECK (length(state_hash) = 32),
		expires_at INTEGER NOT NULL
	) WITHOUT ROWID;
	CREATE INDEX oidc_used_states_expires_at ON oidc_used_states (expires_at);
	CREATE TABLE sip_trunks (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE CHECK (name != ''),
		enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
		inbound_cidrs TEXT NOT NULL CHECK (json_valid(inbound_cidrs) AND json_type(inbound_cidrs) = 'array'
			AND json_array_length(inbound_cidrs) > 0),
		callback_uri TEXT NOT NULL,
		callback_number TEXT NOT NULL,
		smsc TEXT NOT NULL,
		created_at INTEGER NOT NULL
	);
	CREATE TABLE calls (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		incident_id INTEGER NOT NULL REFERENCES incidents (id) ON DELETE CASCADE,
		call_id TEXT NOT NULL,
		direction TEXT NOT NULL CHECK (direction IN ('in', 'out')),
		callback_of INTEGER REFERENCES calls (id) ON DELETE SET NULL,
		trunk TEXT NOT NULL,
		service TEXT NOT NULL,
		number TEXT NOT NULL,
		state TEXT NOT NULL CHECK (state IN ('ringing', 'calling', 'answered', 'abandoned', 'unanswered', 'failed',
			'ended')),
		locations TEXT NOT NULL CHECK (json_valid(locations) AND json_type(locations) = 'array'),
		placed_by TEXT,
		answered_by TEXT,
		answered_at INTEGER,
		end_code INTEGER,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL,
		ended_at INTEGER,
		CHECK ((state IN ('ringing', 'calling', 'answered')) = (ended_at IS NULL)),
		CHECK ((answered_by IS NULL) = (answered_at IS NULL)),
		CHECK (state != 'answered' OR answered_at IS NOT NULL),
		CHECK ((direction = 'out') = (placed_by IS NOT NULL)),
		CHECK (direction = 'out' OR state NOT IN ('calling', 'unanswered', 'failed')),
		CHECK (direction = 'in' OR state NOT IN ('ringing', 'abandoned')),
		CHECK (direction = 'out' OR callback_of IS NULL)
	);
	CREATE INDEX calls_incident_id ON calls (incident_id, id);
	CREATE INDEX calls_number ON calls (number);
	CREATE INDEX calls_callback_of ON calls (callback_of);
	CREATE INDEX calls_created_at ON calls (created_at);`,
	`ALTER TABLE users ADD COLUMN available INTEGER NOT NULL DEFAULT 1 CHECK (available IN (0, 1));
	CREATE TABLE queue_settings (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		warning_after_seconds INTEGER NOT NULL CHECK (warning_after_seconds BETWEEN 5 AND 300)
	);
	INSERT INTO queue_settings VALUES (1, 15);
	CREATE INDEX calls_state ON calls (state, direction);`,
	`CREATE TABLE incident_notes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		incident_id INTEGER NOT NULL REFERENCES incidents (id) ON DELETE CASCADE,
		author TEXT NOT NULL CHECK (author != ''),
		text TEXT NOT NULL CHECK (text != '' AND length(text) <= 4000),
		created_at INTEGER NOT NULL
	);
	CREATE INDEX incident_notes_incident_id ON incident_notes (incident_id, id);`,
	`CREATE TABLE incident_locations (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		incident_id INTEGER NOT NULL REFERENCES incidents (id) ON DELETE CASCADE,
		location TEXT CHECK (location IS NULL OR (json_valid(location) AND json_type(location) = 'object')),
		set_by TEXT NOT NULL CHECK (set_by != ''),
		created_at INTEGER NOT NULL
	);
	CREATE INDEX incident_locations_incident_id ON incident_locations (incident_id, id);`,
	`ALTER TABLE calls ADD COLUMN cut_off_by TEXT;
	ALTER TABLE calls ADD COLUMN cut_off_at INTEGER;`,
	`ALTER TABLE incidents ADD COLUMN type TEXT CHECK (type IS NULL OR type != '');
	ALTER TABLE incidents ADD COLUMN disposition TEXT CHECK (disposition IS NULL OR disposition != '');
	CREATE TABLE incident_entries (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		incident_id INTEGER NOT NULL REFERENCES incidents (id) ON DELETE CASCADE,
		kind TEXT NOT NULL CHECK (kind IN ('type', 'closed', 'reopened', 'merged')),
		actor TEXT CHECK (actor IS NULL OR actor != ''),
		value TEXT NOT NULL,
		created_at INTEGER NOT NULL
	);
	CREATE INDEX incident_entries_incident_id ON incident_entries (incident_id, id);`,
	`ALTER TABLE calls ADD COLUMN emergency_call_id TEXT;
	ALTER TABLE calls ADD COLUMN contact TEXT;`,
	`PRAGMA writable_schema = ON;
	UPDATE sqlite_schema SET sql = replace(sql, 'CHECK (role_id IN (1, 2))', 'CHECK (role_id IN (1, 2, 3))')
		WHERE type = 'table' AND name = 'users';
	PRAGMA writable_schema = RESET;
	CREATE TEMP TABLE migrated (ok INTEGER CHECK (ok = 1));
	INSERT INTO migrated SELECT count(*) FROM sqlite_schema WHERE name = 'users' AND sql LIKE '%role_id IN (1, 2, 3)%';
	DROP TABLE migrated;`,
	`ALTER TABLE calls ADD COLUMN caller_uris TEXT NOT NULL DEFAULT '[]'
		CHECK (json_valid(caller_uris) AND json_type(caller_uris) = 'array');`,
	`CREATE TABLE audit_events (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		created_at INTEGER NOT NULL,
		actor TEXT NOT NULL,
		action TEXT NOT NULL CHECK (action != ''),
		ip TEXT NOT NULL,
		details TEXT NOT NULL
	);
	CREATE INDEX audit_events_created_at ON audit_events (created_at, id);
	CREATE INDEX audit_events_actor ON audit_events (actor, created_at);
	CREATE INDEX audit_events_action ON audit_events (action, created_at);
	ALTER TABLE retention ADD COLUMN audit_days INTEGER NOT NULL DEFAULT 31 CHECK (audit_days BETWEEN 1 AND 3650);`,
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

type scanner interface {
	Scan(dest ...any) error
}

func each(ctx context.Context, q querier, query string, fn func(scanner) error, args ...any) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}

	defer func() { _ = rows.Close() }()

	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}

	return rows.Err()
}

func checkAffected(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}

	if n == 0 {
		return ErrNotFound
	}

	return nil
}

func nullableString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}
