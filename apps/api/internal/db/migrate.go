package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

func Migrate(ctx context.Context, database *sql.DB) error {
	// ── Core tables ──────────────────────────────────────────────────────────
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
			created_at     TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS flight_searches (
			id                    INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id               INTEGER NOT NULL,
			title                 TEXT NOT NULL,
			cabin_class           TEXT NOT NULL,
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
			id               INTEGER PRIMARY KEY AUTOINCREMENT,
			search_id        INTEGER NOT NULL,
			currency         TEXT NOT NULL,
			total_price_cents INTEGER NOT NULL,
			observed_at      TEXT NOT NULL,
			provider         TEXT NOT NULL,
			deeplink         TEXT NOT NULL,
			raw_payload      TEXT NOT NULL,
			flight_date      TEXT NOT NULL DEFAULT '',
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
		// Sessions: idle timeout tracked via last_active_at
		`CREATE TABLE IF NOT EXISTS sessions (
			token          TEXT PRIMARY KEY,
			user_id        INTEGER NOT NULL,
			created_at     TEXT NOT NULL,
			last_active_at TEXT NOT NULL,
			FOREIGN KEY(user_id) REFERENCES users(id)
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

	// ── Additive column migrations (safe on existing databases) ──────────────
	type colDef struct{ table, column, definition string }
	addCols := []colDef{
		{"users",            "username",      "TEXT NOT NULL DEFAULT ''"},
		{"users",            "is_admin",      "INTEGER NOT NULL DEFAULT 0"},
		{"users",            "password_hash", "TEXT NOT NULL DEFAULT ''"},
		{"price_snapshots",  "flight_date",   "TEXT NOT NULL DEFAULT ''"},
	}
	for _, c := range addCols {
		_, err := database.ExecContext(ctx,
			fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", c.table, c.column, c.definition))
		if err != nil && !strings.Contains(err.Error(), "duplicate column name") {
			return fmt.Errorf("add column %s.%s: %w", c.table, c.column, err)
		}
	}

	// ── Indexes ───────────────────────────────────────────────────────────────
	indexes := []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_users_username
		    ON users(username) WHERE username != ''`,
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
