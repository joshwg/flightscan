package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"flightscan/apps/api/internal/model"
)

type Repository struct {
	db *sql.DB
}

var ErrNotFound = errors.New("not found")

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// ─── Health ───────────────────────────────────────────────────────────────────

// HealthStat holds the summary counts returned by a single DB ping.
type HealthStat struct {
	Users    int
	Admins   int
	Searches int
}

// HealthStats runs a single JOIN query — no nested queries, safe with MaxOpenConns(1).
func (r *Repository) HealthStats(ctx context.Context) (HealthStat, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT
			COUNT(DISTINCT u.id)                   AS users,
			COUNT(DISTINCT CASE WHEN u.is_admin=1 THEN u.id END) AS admins,
			COUNT(DISTINCT fs.id)                  AS searches
		FROM users u
		LEFT JOIN flight_searches fs ON fs.user_id = u.id
	`)
	var s HealthStat
	if err := row.Scan(&s.Users, &s.Admins, &s.Searches); err != nil {
		return HealthStat{}, fmt.Errorf("health stats: %w", err)
	}
	return s, nil
}

// ─── User CRUD ────────────────────────────────────────────────────────────────

const userSelect = `SELECT id, username, name, email, phone, timezone,
	sms_enabled, email_enabled, is_admin, password_hash, created_at FROM users`

func (r *Repository) CreateUser(ctx context.Context, user model.User) (model.User, error) {
	if user.Timezone == "" {
		user.Timezone = "America/Chicago"
	}
	user.CreatedAt = time.Now().UTC()
	result, err := r.db.ExecContext(ctx,
		`INSERT INTO users
		 (username, name, email, phone, timezone, sms_enabled, email_enabled, is_admin, password_hash, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		user.Username,
		user.Name,
		strings.ToLower(user.Email),
		user.Phone,
		user.Timezone,
		boolToInt(user.SMSEnabled),
		boolToInt(user.EmailEnabled),
		boolToInt(user.IsAdmin),
		user.PasswordHash,
		user.CreatedAt.Format(time.RFC3339),
	)
	if err != nil {
		return model.User{}, fmt.Errorf("insert user: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return model.User{}, fmt.Errorf("user last insert id: %w", err)
	}
	user.ID = id
	user.PasswordHash = "" // never return hash
	return user, nil
}

func (r *Repository) ListUsers(ctx context.Context) ([]model.User, error) {
	rows, err := r.db.QueryContext(ctx, userSelect+` ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("query users: %w", err)
	}
	defer rows.Close()

	var users []model.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (r *Repository) GetUser(ctx context.Context, userID int64) (model.User, error) {
	row := r.db.QueryRowContext(ctx, userSelect+` WHERE id = ?`, userID)
	u, err := scanUser(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.User{}, ErrNotFound
		}
		return model.User{}, err
	}
	return u, nil
}

func (r *Repository) GetUserByUsername(ctx context.Context, username string) (model.User, error) {
	row := r.db.QueryRowContext(ctx, userSelect+` WHERE username = ?`, username)
	u, err := scanUser(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.User{}, ErrNotFound
		}
		return model.User{}, err
	}
	return u, nil
}

func (r *Repository) CountAdmins(ctx context.Context) (int, error) {
	row := r.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM users WHERE is_admin = 1`)
	var count int
	if err := row.Scan(&count); err != nil {
		return 0, fmt.Errorf("count admins: %w", err)
	}
	return count, nil
}

func (r *Repository) UpdateUser(ctx context.Context, userID int64, user model.User) (model.User, error) {
	result, err := r.db.ExecContext(ctx,
		`UPDATE users SET username=?, name=?, email=?, phone=?, timezone=?,
		 sms_enabled=?, email_enabled=?, is_admin=? WHERE id=?`,
		user.Username,
		user.Name,
		strings.ToLower(user.Email),
		user.Phone,
		user.Timezone,
		boolToInt(user.SMSEnabled),
		boolToInt(user.EmailEnabled),
		boolToInt(user.IsAdmin),
		userID,
	)
	if err != nil {
		return model.User{}, fmt.Errorf("update user: %w", err)
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return model.User{}, ErrNotFound
	}
	return r.GetUser(ctx, userID)
}

func (r *Repository) SetUserPassword(ctx context.Context, userID int64, hash string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE users SET password_hash=? WHERE id=?`, hash, userID)
	if err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) DeleteUser(ctx context.Context, userID int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck

	rows, err := tx.QueryContext(ctx, `SELECT id FROM flight_searches WHERE user_id = ?`, userID)
	if err != nil {
		return fmt.Errorf("query searches for user: %w", err)
	}
	var searchIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err == nil {
			searchIDs = append(searchIDs, id)
		}
	}
	rows.Close()

	for _, sid := range searchIDs {
		tx.ExecContext(ctx, `DELETE FROM price_snapshots WHERE search_id = ?`, sid)  //nolint:errcheck
		tx.ExecContext(ctx, `DELETE FROM search_airlines WHERE search_id = ?`, sid)  //nolint:errcheck
		tx.ExecContext(ctx, `DELETE FROM notifications WHERE search_id = ?`, sid)    //nolint:errcheck
	}
	tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)          //nolint:errcheck
	tx.ExecContext(ctx, `DELETE FROM flight_searches WHERE user_id = ?`, userID)   //nolint:errcheck
	tx.ExecContext(ctx, `DELETE FROM notifications WHERE user_id = ?`, userID)     //nolint:errcheck

	result, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, userID)
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// ─── Sessions ─────────────────────────────────────────────────────────────────

func (r *Repository) CreateSession(ctx context.Context, session model.Session) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO sessions (token, user_id, created_at, last_active_at) VALUES (?, ?, ?, ?)`,
		session.Token,
		session.UserID,
		session.CreatedAt.Format(time.RFC3339),
		session.LastActiveAt.Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

func (r *Repository) GetSession(ctx context.Context, token string) (model.Session, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT token, user_id, created_at, last_active_at FROM sessions WHERE token = ?`, token)

	var s model.Session
	var createdAt, lastActiveAt string
	if err := row.Scan(&s.Token, &s.UserID, &createdAt, &lastActiveAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.Session{}, ErrNotFound
		}
		return model.Session{}, fmt.Errorf("scan session: %w", err)
	}
	s.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	s.LastActiveAt, _ = time.Parse(time.RFC3339, lastActiveAt)
	return s, nil
}

func (r *Repository) TouchSession(ctx context.Context, token string, at time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE sessions SET last_active_at = ? WHERE token = ?`,
		at.Format(time.RFC3339), token)
	return err
}

func (r *Repository) DeleteSession(ctx context.Context, token string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE token = ?`, token)
	return err
}

func (r *Repository) DeleteExpiredSessions(ctx context.Context) error {
	cutoff := time.Now().UTC().Add(-model.IdleTimeout).Format(time.RFC3339)
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM sessions WHERE last_active_at < ?`, cutoff)
	return err
}

// ─── Searches ─────────────────────────────────────────────────────────────────

func (r *Repository) CreateSearch(ctx context.Context, search model.FlightSearch) (model.FlightSearch, error) {
	count, err := r.countUserSearches(ctx, search.UserID)
	if err != nil {
		return model.FlightSearch{}, err
	}
	if count >= 20 {
		return model.FlightSearch{}, errors.New("users may track at most 20 searches")
	}
	if !search.Active {
		search.Active = true
	}
	search.CreatedAt = time.Now().UTC()
	result, err := r.db.ExecContext(ctx,
		`INSERT INTO flight_searches (
			user_id, title, cabin_class, origin_airport, destination_airport, trip_type,
			direct_only, departure_date, departure_flex_days, return_date, return_flex_days,
			active, created_at
		 ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		search.UserID, search.Title, search.CabinClass,
		strings.ToUpper(search.OriginAirport), strings.ToUpper(search.DestinationAirport),
		search.TripType, boolToInt(search.DirectOnly),
		search.DepartureDate.Format("2006-01-02"), search.DepartureFlexDays,
		nullableDate(search.ReturnDate), search.ReturnFlexDays,
		boolToInt(search.Active), search.CreatedAt.Format(time.RFC3339),
	)
	if err != nil {
		return model.FlightSearch{}, fmt.Errorf("insert search: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return model.FlightSearch{}, fmt.Errorf("search last insert id: %w", err)
	}
	search.ID = id
	if err := r.replaceAirlines(ctx, search.ID, search.IncludeAirlines, search.ExcludeAirlines); err != nil {
		return model.FlightSearch{}, err
	}
	return search, nil
}

// listSearches runs query with args, drains rows into a slice, closes the rows,
// then loads airlines in a second pass — avoids nested queries on the same
// single-connection pool (which deadlocks with MaxOpenConns(1)).
func (r *Repository) listSearches(ctx context.Context, query string, args ...any) ([]model.FlightSearch, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query searches: %w", err)
	}

	// Phase 1: drain all rows so the connection is released before any inner query.
	var searches []model.FlightSearch
	for rows.Next() {
		s, err := scanSearch(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		searches = append(searches, s)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Phase 2: load airline lists now that the outer rows cursor is closed.
	for i, s := range searches {
		al, err := r.loadAirlines(ctx, s.ID)
		if err != nil {
			return nil, err
		}
		searches[i].IncludeAirlines = al.include
		searches[i].ExcludeAirlines = al.exclude
	}
	return searches, nil
}

func (r *Repository) ListSearchesByUser(ctx context.Context, userID int64) ([]model.FlightSearch, error) {
	return r.listSearches(ctx, searchSelect+` WHERE user_id = ? ORDER BY id DESC`, userID)
}

func (r *Repository) GetSearch(ctx context.Context, searchID int64) (model.FlightSearch, error) {
	row := r.db.QueryRowContext(ctx, searchSelect+` WHERE id = ?`, searchID)
	s, err := scanSearch(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.FlightSearch{}, ErrNotFound
		}
		return model.FlightSearch{}, err
	}
	al, err := r.loadAirlines(ctx, s.ID)
	if err != nil {
		return model.FlightSearch{}, err
	}
	s.IncludeAirlines = al.include
	s.ExcludeAirlines = al.exclude
	return s, nil
}

func (r *Repository) UpdateSearch(ctx context.Context, searchID int64, search model.FlightSearch) (model.FlightSearch, error) {
	result, err := r.db.ExecContext(ctx,
		`UPDATE flight_searches SET
			title=?, cabin_class=?, origin_airport=?, destination_airport=?, trip_type=?,
			direct_only=?, departure_date=?, departure_flex_days=?, return_date=?, return_flex_days=?, active=?
		 WHERE id=?`,
		search.Title, search.CabinClass,
		strings.ToUpper(search.OriginAirport), strings.ToUpper(search.DestinationAirport),
		search.TripType, boolToInt(search.DirectOnly),
		search.DepartureDate.Format("2006-01-02"), search.DepartureFlexDays,
		nullableDate(search.ReturnDate), search.ReturnFlexDays,
		boolToInt(search.Active), searchID,
	)
	if err != nil {
		return model.FlightSearch{}, fmt.Errorf("update search: %w", err)
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return model.FlightSearch{}, ErrNotFound
	}
	if err := r.replaceAirlines(ctx, searchID, search.IncludeAirlines, search.ExcludeAirlines); err != nil {
		return model.FlightSearch{}, err
	}
	return r.GetSearch(ctx, searchID)
}

func (r *Repository) DeleteSearch(ctx context.Context, searchID int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck

	tx.ExecContext(ctx, `DELETE FROM price_snapshots WHERE search_id = ?`, searchID) //nolint:errcheck
	tx.ExecContext(ctx, `DELETE FROM search_airlines WHERE search_id = ?`, searchID) //nolint:errcheck
	tx.ExecContext(ctx, `DELETE FROM notifications WHERE search_id = ?`, searchID)   //nolint:errcheck

	result, err := tx.ExecContext(ctx, `DELETE FROM flight_searches WHERE id = ?`, searchID)
	if err != nil {
		return fmt.Errorf("delete search: %w", err)
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

func (r *Repository) ActiveSearches(ctx context.Context) ([]model.FlightSearch, error) {
	return r.listSearches(ctx, searchSelect+` WHERE active = 1 ORDER BY id`)
}

// ─── Snapshots & notifications ────────────────────────────────────────────────

// GetPriceStats returns current, lowest, and highest prices for a search plus
// one data point per UTC day for the past 30 days (last snapshot per day).
func (r *Repository) GetPriceStats(ctx context.Context, searchID int64) (model.PriceStats, error) {
	// ── Overview: current, min, max ──────────────────────────────────────────
	overviewRow := r.db.QueryRowContext(ctx, `
		SELECT
			curr.total_price_cents,
			curr.observed_at,
			curr.currency,
			agg.lo,
			agg.hi
		FROM (
			SELECT total_price_cents, observed_at, currency
			FROM price_snapshots
			WHERE search_id = ?
			ORDER BY observed_at DESC
			LIMIT 1
		) curr
		JOIN (
			SELECT MIN(total_price_cents) AS lo, MAX(total_price_cents) AS hi
			FROM price_snapshots
			WHERE search_id = ?
		) agg ON 1=1
	`, searchID, searchID)

	var (
		stats       model.PriceStats
		observedStr string
	)
	err := overviewRow.Scan(
		&stats.CurrentPriceCents,
		&observedStr,
		&stats.Currency,
		&stats.LowestPriceCents,
		&stats.HighestPriceCents,
	)
	if err == sql.ErrNoRows {
		return model.PriceStats{HasData: false, DailySeries: []model.DailyPrice{}}, nil
	}
	if err != nil {
		return model.PriceStats{}, fmt.Errorf("price stats overview: %w", err)
	}
	stats.HasData = true
	stats.LastUpdated, _ = time.Parse(time.RFC3339, observedStr)

	// ── Daily series: last price per UTC day, past 30 days ───────────────────
	rows, err := r.db.QueryContext(ctx, `
		SELECT day, total_price_cents, currency
		FROM (
			SELECT
				date(observed_at) AS day,
				total_price_cents,
				currency,
				ROW_NUMBER() OVER (
					PARTITION BY date(observed_at)
					ORDER BY observed_at DESC
				) AS rn
			FROM price_snapshots
			WHERE search_id = ?
			  AND datetime(observed_at) >= datetime('now', '-30 days')
		)
		WHERE rn = 1
		ORDER BY day ASC
	`, searchID)
	if err != nil {
		return model.PriceStats{}, fmt.Errorf("price stats series: %w", err)
	}
	defer rows.Close()

	stats.DailySeries = []model.DailyPrice{}
	for rows.Next() {
		var dp model.DailyPrice
		if err := rows.Scan(&dp.Date, &dp.PriceCents, &dp.Currency); err != nil {
			return model.PriceStats{}, fmt.Errorf("scan daily price: %w", err)
		}
		stats.DailySeries = append(stats.DailySeries, dp)
	}
	if err := rows.Err(); err != nil {
		return model.PriceStats{}, err
	}

	// ── Window prices: per-flight-date prices from the most recent sweep ───────
	// Groups snapshots by flight_date from the single most recent observed_at day
	// that has per-date data.  Empty for non-flex searches or pre-feature data.
	wrows, err := r.db.QueryContext(ctx, `
		SELECT flight_date, total_price_cents, currency
		FROM (
			SELECT
				flight_date,
				total_price_cents,
				currency,
				ROW_NUMBER() OVER (
					PARTITION BY flight_date
					ORDER BY observed_at DESC
				) AS rn
			FROM price_snapshots
			WHERE search_id = ?
			  AND flight_date != ''
			  AND date(observed_at) = (
				  SELECT date(MAX(observed_at))
				  FROM price_snapshots
				  WHERE search_id = ? AND flight_date != ''
			  )
		)
		WHERE rn = 1
		ORDER BY flight_date ASC
	`, searchID, searchID)
	if err != nil {
		return model.PriceStats{}, fmt.Errorf("price stats window: %w", err)
	}
	defer wrows.Close()

	stats.WindowPrices = []model.WindowPrice{}
	var windowMinCents int
	var windowPricesRaw []model.WindowPrice
	for wrows.Next() {
		var wp model.WindowPrice
		if err := wrows.Scan(&wp.FlightDate, &wp.PriceCents, &wp.Currency); err != nil {
			return model.PriceStats{}, fmt.Errorf("scan window price: %w", err)
		}
		windowPricesRaw = append(windowPricesRaw, wp)
		if windowMinCents == 0 || wp.PriceCents < windowMinCents {
			windowMinCents = wp.PriceCents
		}
	}

	// Annotate: mark which is exact date and which is the lowest.
	if len(windowPricesRaw) > 1 { // Only show window when there are multiple dates.
		// The "exact" date needs the search's departure date — fetch it.
		var exactDate string
		r.db.QueryRowContext(ctx,
			`SELECT departure_date FROM flight_searches WHERE id = ?`, searchID,
		).Scan(&exactDate) // best-effort; empty string if no row

		for i := range windowPricesRaw {
			wp := &windowPricesRaw[i]
			wp.IsExactDate = (wp.FlightDate == exactDate)
			wp.IsLowestInWindow = (wp.PriceCents == windowMinCents)
			stats.WindowPrices = append(stats.WindowPrices, *wp)
		}
	}

	return stats, nil
}

func (r *Repository) RecordSnapshot(ctx context.Context, snapshot model.PriceSnapshot) error {
	payload, err := json.Marshal(snapshot.RawPayload)
	if err != nil {
		return fmt.Errorf("marshal raw payload: %w", err)
	}
	_, err = r.db.ExecContext(ctx,
		`INSERT INTO price_snapshots
		 (search_id, currency, total_price_cents, observed_at, provider, deeplink, raw_payload, flight_date)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		snapshot.SearchID, snapshot.Currency, snapshot.TotalPriceCents,
		snapshot.ObservedAt.Format(time.RFC3339), snapshot.Provider, snapshot.DeepLink,
		string(payload), snapshot.FlightDate,
	)
	return err
}

func (r *Repository) BestSnapshot(ctx context.Context, searchID int64) (*model.PriceSnapshot, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, search_id, currency, total_price_cents, observed_at, provider, deeplink, raw_payload, flight_date
		 FROM price_snapshots WHERE search_id = ? ORDER BY total_price_cents ASC, observed_at DESC LIMIT 1`,
		searchID)
	s, err := scanSnapshot(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *Repository) ListSnapshots(ctx context.Context, searchID int64) ([]model.PriceSnapshot, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, search_id, currency, total_price_cents, observed_at, provider, deeplink, raw_payload, flight_date
		 FROM price_snapshots WHERE search_id = ? ORDER BY observed_at DESC`,
		searchID)
	if err != nil {
		return nil, fmt.Errorf("query snapshots: %w", err)
	}
	defer rows.Close()

	var snaps []model.PriceSnapshot
	for rows.Next() {
		s, err := scanSnapshot(rows)
		if err != nil {
			return nil, err
		}
		snaps = append(snaps, s)
	}
	return snaps, rows.Err()
}

func (r *Repository) CreateNotification(ctx context.Context, n model.Notification) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO notifications (user_id, search_id, channel, event_type, message, sent_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		n.UserID, n.SearchID, n.Channel, n.EventType, n.Message, n.SentAt.Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("insert notification: %w", err)
	}
	return nil
}

// ─── Internal helpers ─────────────────────────────────────────────────────────

func (r *Repository) countUserSearches(ctx context.Context, userID int64) (int, error) {
	row := r.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM flight_searches WHERE user_id = ?`, userID)
	var count int
	if err := row.Scan(&count); err != nil {
		return 0, fmt.Errorf("count searches: %w", err)
	}
	return count, nil
}

type userScanner interface{ Scan(dest ...any) error }
type searchScanner interface{ Scan(dest ...any) error }
type snapshotScanner interface{ Scan(dest ...any) error }

func scanUser(s userScanner) (model.User, error) {
	var u model.User
	var sms, email, isAdmin int
	var createdAt string
	if err := s.Scan(&u.ID, &u.Username, &u.Name, &u.Email, &u.Phone, &u.Timezone,
		&sms, &email, &isAdmin, &u.PasswordHash, &createdAt); err != nil {
		return model.User{}, fmt.Errorf("scan user: %w", err)
	}
	u.SMSEnabled = sms == 1
	u.EmailEnabled = email == 1
	u.IsAdmin = isAdmin == 1
	u.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return u, nil
}

const searchSelect = `SELECT id, user_id, title, cabin_class, origin_airport, destination_airport, trip_type,
	direct_only, departure_date, departure_flex_days, return_date, return_flex_days, active, created_at
	FROM flight_searches`

func scanSearch(s searchScanner) (model.FlightSearch, error) {
	var f model.FlightSearch
	var directOnly, active int
	var departureDate string
	var returnDate sql.NullString
	var createdAt string

	if err := s.Scan(&f.ID, &f.UserID, &f.Title, &f.CabinClass, &f.OriginAirport, &f.DestinationAirport,
		&f.TripType, &directOnly, &departureDate, &f.DepartureFlexDays, &returnDate, &f.ReturnFlexDays,
		&active, &createdAt); err != nil {
		return model.FlightSearch{}, err
	}
	f.DirectOnly = directOnly == 1
	f.Active = active == 1
	var err error
	f.DepartureDate, err = time.Parse("2006-01-02", departureDate)
	if err != nil {
		return model.FlightSearch{}, fmt.Errorf("parse departure date: %w", err)
	}
	if returnDate.Valid {
		t, err := time.Parse("2006-01-02", returnDate.String)
		if err != nil {
			return model.FlightSearch{}, fmt.Errorf("parse return date: %w", err)
		}
		f.ReturnDate = &t
	}
	f.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return f, nil
}

func scanSnapshot(s snapshotScanner) (model.PriceSnapshot, error) {
	var snap model.PriceSnapshot
	var observedAt, rawPayload string
	if err := s.Scan(&snap.ID, &snap.SearchID, &snap.Currency, &snap.TotalPriceCents,
		&observedAt, &snap.Provider, &snap.DeepLink, &rawPayload, &snap.FlightDate); err != nil {
		return model.PriceSnapshot{}, fmt.Errorf("scan snapshot: %w", err)
	}
	snap.ObservedAt, _ = time.Parse(time.RFC3339, observedAt)
	_ = json.Unmarshal([]byte(rawPayload), &snap.RawPayload)
	return snap, nil
}

type airlinesSet struct{ include, exclude []string }

func (r *Repository) loadAirlines(ctx context.Context, searchID int64) (airlinesSet, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT airline_code, mode FROM search_airlines WHERE search_id = ? ORDER BY airline_code`, searchID)
	if err != nil {
		return airlinesSet{}, fmt.Errorf("query airlines: %w", err)
	}
	defer rows.Close()

	// Initialise to empty slices (not nil) so JSON encodes as [] not null.
	result := airlinesSet{include: []string{}, exclude: []string{}}
	for rows.Next() {
		var code, mode string
		if err := rows.Scan(&code, &mode); err != nil {
			return airlinesSet{}, fmt.Errorf("scan airline: %w", err)
		}
		if mode == "include" {
			result.include = append(result.include, code)
		} else {
			result.exclude = append(result.exclude, code)
		}
	}
	return result, rows.Err()
}

func (r *Repository) replaceAirlines(ctx context.Context, searchID int64, include, exclude []string) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM search_airlines WHERE search_id = ?`, searchID); err != nil {
		return fmt.Errorf("delete airlines: %w", err)
	}
	for _, code := range include {
		if _, err := r.db.ExecContext(ctx,
			`INSERT INTO search_airlines (search_id, airline_code, mode) VALUES (?, ?, 'include')`,
			searchID, strings.ToUpper(code)); err != nil {
			return fmt.Errorf("insert include airline: %w", err)
		}
	}
	for _, code := range exclude {
		if _, err := r.db.ExecContext(ctx,
			`INSERT INTO search_airlines (search_id, airline_code, mode) VALUES (?, ?, 'exclude')`,
			searchID, strings.ToUpper(code)); err != nil {
			return fmt.Errorf("insert exclude airline: %w", err)
		}
	}
	return nil
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func nullableDate(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02")
}
