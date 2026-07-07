package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

func Migrate(ctx context.Context, database *sql.DB) error {
	// ── Core tables (new databases) ───────────────────────────────────────────
	// CHECK (username != '') enforces non-empty at the DB level for all new rows.
	statements := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id             INTEGER PRIMARY KEY AUTOINCREMENT,
			username       TEXT NOT NULL DEFAULT '',
			name           TEXT NOT NULL,
			email          TEXT NOT NULL DEFAULT '',
			phone          TEXT NOT NULL DEFAULT '',
			timezone       TEXT NOT NULL DEFAULT 'America/Chicago',
			sms_enabled    INTEGER NOT NULL DEFAULT 1,
			email_enabled  INTEGER NOT NULL DEFAULT 1,
			is_admin       INTEGER NOT NULL DEFAULT 0,
			password_hash  TEXT NOT NULL DEFAULT '',
			created_at     TEXT NOT NULL,
			terms_agreed_at TEXT,
			CHECK (username != '')
		)`,
		`CREATE TABLE IF NOT EXISTS flight_searches (
			id                    INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id               INTEGER NOT NULL,
			title                 TEXT NOT NULL,
			cabin_class           TEXT NOT NULL,
			fare_subtype          TEXT NOT NULL DEFAULT 'any',
			origin_airport        TEXT NOT NULL,
			destination_airport   TEXT NOT NULL,
			trip_type             TEXT NOT NULL,
			direct_only           INTEGER NOT NULL,
			departure_date        TEXT NOT NULL,
			departure_flex_days   INTEGER NOT NULL DEFAULT 0,
			return_date           TEXT,
			return_flex_days      INTEGER NOT NULL DEFAULT 0,
			active                INTEGER NOT NULL DEFAULT 1,
			created_at            TEXT NOT NULL,
			FOREIGN KEY(user_id) REFERENCES users(id)
		)`,
		`CREATE TABLE IF NOT EXISTS search_airlines (
			search_id    INTEGER NOT NULL,
			airline_code TEXT NOT NULL,
			mode         TEXT NOT NULL,
			PRIMARY KEY (search_id, airline_code, mode),
			FOREIGN KEY(search_id) REFERENCES flight_searches(id)
		)`,
		`CREATE TABLE IF NOT EXISTS price_snapshots (
			id                INTEGER PRIMARY KEY AUTOINCREMENT,
			search_id         INTEGER NOT NULL,
			currency          TEXT NOT NULL,
			total_price_cents INTEGER NOT NULL,
			observed_at       TEXT NOT NULL,
			provider          TEXT NOT NULL,
			deeplink          TEXT NOT NULL,
			raw_payload       TEXT NOT NULL,
			flight_date       TEXT NOT NULL DEFAULT '',
			return_date       TEXT,                    -- nullable: NULL for one-way searches
			snapshot_type     TEXT NOT NULL DEFAULT '',
			FOREIGN KEY(search_id) REFERENCES flight_searches(id)
		)`,
		`CREATE TABLE IF NOT EXISTS notifications (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id    INTEGER NOT NULL,
			search_id  INTEGER NOT NULL,
			channel    TEXT NOT NULL,
			event_type TEXT NOT NULL,
			message    TEXT NOT NULL,
			sent_at    TEXT NOT NULL,
			FOREIGN KEY(user_id)   REFERENCES users(id),
			FOREIGN KEY(search_id) REFERENCES flight_searches(id)
		)`,
		`CREATE TABLE IF NOT EXISTS sessions (
			token          TEXT PRIMARY KEY,
			user_id        INTEGER NOT NULL,
			created_at     TEXT NOT NULL,
			last_active_at TEXT NOT NULL,
			FOREIGN KEY(user_id) REFERENCES users(id)
		)`,
		// Sweep history — one row per RunDailySweep execution
		`CREATE TABLE IF NOT EXISTS sweeps (
			id             INTEGER PRIMARY KEY AUTOINCREMENT,
			ran_at         TEXT NOT NULL,
			total_searches INTEGER NOT NULL DEFAULT 0,
			unique_routes  INTEGER NOT NULL DEFAULT 0,
			improved       INTEGER NOT NULL DEFAULT 0,
			errors         INTEGER NOT NULL DEFAULT 0
		)`,
		// Audit event log — manual scans, nightly scans, search creation, …
		`CREATE TABLE IF NOT EXISTS event_log (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			occurred_at TEXT NOT NULL,
			event_type  TEXT NOT NULL,
			user_id     INTEGER NOT NULL DEFAULT 0,
			username    TEXT NOT NULL DEFAULT '',
			search_id   INTEGER NOT NULL DEFAULT 0,
			detail      TEXT NOT NULL DEFAULT ''
		)`,
		// Reference data — populated by scripts/seed-reference-data.sh
		`CREATE TABLE IF NOT EXISTS ref_airlines (
			iata    TEXT PRIMARY KEY,
			icao    TEXT NOT NULL DEFAULT '',
			name    TEXT NOT NULL,
			country TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS ref_airports (
			iata     TEXT PRIMARY KEY,
			icao     TEXT NOT NULL DEFAULT '',
			name     TEXT NOT NULL,
			city     TEXT NOT NULL,
			country  TEXT NOT NULL,
			timezone TEXT NOT NULL
		)`,
	}
	for _, stmt := range statements {
		if _, err := database.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("exec migration: %w", err)
		}
	}

	// ── Rebuild users table on existing databases ─────────────────────────────
	// Adds: CHECK (username != ''), terms_agreed_at column, any missing columns.
	// SQLite can't ALTER TABLE to add constraints, so we rebuild:
	//   users_new (with constraint) → copy → drop users → rename.
	if err := rebuildUsers(ctx, database); err != nil {
		return fmt.Errorf("rebuild users: %w", err)
	}

	// ── Additive column migrations (safe on existing databases) ──────────────
	type colDef struct{ table, column, definition string }
	addCols := []colDef{
		{"price_snapshots", "flight_date",    "TEXT NOT NULL DEFAULT ''"},
		{"price_snapshots", "return_date",    "TEXT"},                      // NULL for one-way
		{"price_snapshots", "snapshot_type",  "TEXT NOT NULL DEFAULT ''"},  // 'exact' or 'best'
		{"flight_searches", "fare_subtype",   "TEXT NOT NULL DEFAULT 'any'"}, // 'any', 'basic', 'standard', 'flexible'
	}
	for _, c := range addCols {
		_, err := database.ExecContext(ctx,
			fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", c.table, c.column, c.definition))
		if err != nil && !strings.Contains(err.Error(), "duplicate column name") {
			return fmt.Errorf("add column %s.%s: %w", c.table, c.column, err)
		}
	}

	// ── One-time data backfills ───────────────────────────────────────────────
	// Snapshots created before snapshot_type was introduced have snapshot_type=''.
	// Treat them as 'exact' (they were single-date runs, so exact = best).
	// This is idempotent — future runs find zero rows to update.
	if _, err := database.ExecContext(ctx,
		`UPDATE price_snapshots SET snapshot_type = 'exact' WHERE snapshot_type = ''`); err != nil {
		return fmt.Errorf("backfill snapshot_type: %w", err)
	}

	// ── Indexes ───────────────────────────────────────────────────────────────
	for _, idx := range []string{"idx_users_username", "idx_users_email"} {
		if _, err := database.ExecContext(ctx, `DROP INDEX IF EXISTS `+idx); err != nil {
			return fmt.Errorf("drop index %s: %w", idx, err)
		}
	}
	indexes := []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_users_username
		    ON users(username COLLATE NOCASE) WHERE username != ''`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email
		    ON users(email) WHERE email != ''`,
	}
	for _, idx := range indexes {
		if _, err := database.ExecContext(ctx, idx); err != nil {
			return fmt.Errorf("create index: %w", err)
		}
	}

	return nil
}

// rebuildUsers rebuilds the users table to add CHECK (username != '') and
// any missing columns (terms_agreed_at).  It is idempotent: if the table
// already has the constraint and all columns, it exits immediately.
func rebuildUsers(ctx context.Context, database *sql.DB) error {
	// Check whether the current users table already has the CHECK constraint
	// by inspecting its CREATE statement.
	var createSQL string
	row := database.QueryRowContext(ctx,
		`SELECT sql FROM sqlite_master WHERE type='table' AND name='users'`)
	if err := row.Scan(&createSQL); err != nil {
		return fmt.Errorf("read users DDL: %w", err)
	}

	needsRebuild := !strings.Contains(createSQL, "CHECK")
	if !needsRebuild {
		// Also add any missing additive columns we can handle with ALTER TABLE.
		addCols := []struct{ col, def string }{
			{"terms_agreed_at", "TEXT"},
		}
		for _, c := range addCols {
			_, err := database.ExecContext(ctx,
				fmt.Sprintf("ALTER TABLE users ADD COLUMN %s %s", c.col, c.def))
			if err != nil && !strings.Contains(err.Error(), "duplicate column name") {
				return fmt.Errorf("add column users.%s: %w", c.col, err)
			}
		}
		return nil
	}

	// ── Rebuild with CHECK constraint ─────────────────────────────────────────
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	// Disable FK enforcement so we can move the table.
	if _, err := tx.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return err
	}

	// Create the replacement table with the constraint and all columns.
	if _, err := tx.ExecContext(ctx, `CREATE TABLE users_new (
		id              INTEGER PRIMARY KEY AUTOINCREMENT,
		username        TEXT NOT NULL DEFAULT '' CHECK (username != ''),
		name            TEXT NOT NULL,
		email           TEXT NOT NULL DEFAULT '',
		phone           TEXT NOT NULL DEFAULT '',
		timezone        TEXT NOT NULL DEFAULT 'America/Chicago',
		sms_enabled     INTEGER NOT NULL DEFAULT 1,
		email_enabled   INTEGER NOT NULL DEFAULT 1,
		is_admin        INTEGER NOT NULL DEFAULT 0,
		password_hash   TEXT NOT NULL DEFAULT '',
		created_at      TEXT NOT NULL,
		terms_agreed_at TEXT
	)`); err != nil {
		return fmt.Errorf("create users_new: %w", err)
	}

	// Copy all existing rows, mapping old columns to new.
	// Columns that didn't exist yet default to their new DEFAULT values.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO users_new
		  (id, username, name, email, phone, timezone,
		   sms_enabled, email_enabled, is_admin, password_hash, created_at,
		   terms_agreed_at)
		SELECT
		  id, username, name, email, phone, timezone,
		  sms_enabled, email_enabled, is_admin, password_hash, created_at,
		  CASE WHEN instr(sql, 'terms_agreed_at') > 0 THEN NULL ELSE NULL END
		FROM users u
		LEFT JOIN (
		  SELECT sql FROM sqlite_master WHERE type='table' AND name='users'
		) ddl ON 1=1
	`); err != nil {
		// Simpler copy — just copy what we know exists.
		if _, err2 := tx.ExecContext(ctx, `
			INSERT INTO users_new
			  (id, username, name, email, phone, timezone,
			   sms_enabled, email_enabled, is_admin, password_hash, created_at)
			SELECT
			  id, username, name, email, phone, timezone,
			  sms_enabled, email_enabled, is_admin, password_hash, created_at
			FROM users
		`); err2 != nil {
			return fmt.Errorf("copy to users_new: %w", err2)
		}
	}

	if _, err := tx.ExecContext(ctx, `DROP TABLE users`); err != nil {
		return fmt.Errorf("drop users: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `ALTER TABLE users_new RENAME TO users`); err != nil {
		return fmt.Errorf("rename users_new: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `PRAGMA foreign_keys = ON`); err != nil {
		return err
	}

	return tx.Commit()
}
