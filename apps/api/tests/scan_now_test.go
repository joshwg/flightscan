package tests

// Integration test: "Scan Now" against the real flight pricing API.
//
// This test loads the four canonical flight searches (defined in
// testdata/admin-searches.json) with dates expressed as offsets from today,
// seeds them into an in-memory SQLite database, then runs RunDailySweep with
// the configured flight provider to verify end-to-end price fetching.
//
// The test is skipped automatically when no provider credentials are set, so
// it never blocks CI runs without keys.  Run it manually with:
//
//	DUFFEL_API_KEY=duffel_test_... go test ./tests/... -run TestScanNow -v -timeout 180s

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"flightscan/apps/api/internal/auth"
	"flightscan/apps/api/internal/config"
	"flightscan/apps/api/internal/db"
	"flightscan/apps/api/internal/model"
	"flightscan/apps/api/internal/notify"
	"flightscan/apps/api/internal/search"

	_ "modernc.org/sqlite"
)

// ── Fixture ───────────────────────────────────────────────────────────────────

// searchFixture describes one flight search using relative offsets from today.
// This keeps the test valid regardless of when it is run.
type searchFixture struct {
	Title              string   `json:"title"`
	CabinClass         string   `json:"cabin_class"`
	OriginAirport      string   `json:"origin_airport"`
	DestinationAirport string   `json:"destination_airport"`
	TripType           string   `json:"trip_type"`
	DirectOnly         int      `json:"direct_only"`
	// DaysAhead: departure = today + DaysAhead (UTC).
	DaysAhead          int      `json:"days_ahead"`
	// StayDays: return = departure + StayDays.  0 means one-way.
	StayDays           int      `json:"stay_days"`
	DepartureFlexDays  int      `json:"departure_flex_days"`
	ReturnFlexDays     int      `json:"return_flex_days"`
	IncludeAirlines    []string `json:"include_airlines"`
	ExcludeAirlines    []string `json:"exclude_airlines"`
}

// departureDate returns the absolute departure date for today's run.
func (f searchFixture) departureDate() time.Time {
	return midnight(time.Now().UTC().AddDate(0, 0, f.DaysAhead))
}

// returnDate returns the absolute return date, or nil for one-way.
func (f searchFixture) returnDate() *time.Time {
	if f.StayDays == 0 || f.TripType != "round_trip" {
		return nil
	}
	d := f.departureDate().AddDate(0, 0, f.StayDays)
	return &d
}

// envOrMock returns the named environment variable or fallback if unset.
func envOrMock(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// midnight strips the time component (sets HH:MM:SS to 00:00:00 UTC).
func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// ── Test ──────────────────────────────────────────────────────────────────────

func TestScanNow(t *testing.T) {
	// ── Skip when no live provider credentials are set ───────────────────────
	cfg := config.Config{
		FlightProvider:  envOrMock("FLIGHT_PROVIDER", "duffel"),
		DuffelAPIKey:    os.Getenv("DUFFEL_API_KEY"),
		DuffelBaseURL:   envOrMock("DUFFEL_BASE_URL", "https://api.duffel.com"),
		RapidAPIKey:     os.Getenv("RAPIDAPI_KEY"),
		RapidAPIHost:    os.Getenv("RAPIDAPI_HOST"),
		RapidAPIBaseURL: os.Getenv("RAPIDAPI_BASE_URL"),
	}

	if cfg.FlightProvider != "mock" && cfg.DuffelAPIKey == "" && cfg.RapidAPIKey == "" {
		t.Skip("no live provider credentials set — skipping TestScanNow")
	}

	provider, err := search.NewProvider(cfg)
	if err != nil {
		t.Fatalf("create provider: %v", err)
	}
	t.Logf("Provider: %s", provider.Name())

	// ── Load fixtures ────────────────────────────────────────────────────────
	data, err := os.ReadFile("testdata/admin-searches.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fixtures []searchFixture
	if err := json.Unmarshal(data, &fixtures); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	t.Logf("Loaded %d search fixtures", len(fixtures))

	// ── In-memory database ───────────────────────────────────────────────────
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { database.Close() })

	if err := db.Migrate(context.Background(), database); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	repo := db.NewRepository(database)

	hash, _ := auth.HashPassword("testpass")
	owner, err := repo.CreateUser(context.Background(), model.User{
		Username:     "testadmin",
		Name:         "Test Admin",
		IsAdmin:      true,
		PasswordHash: hash,
		Timezone:     "America/Chicago",
	})
	if err != nil {
		t.Fatalf("create owner: %v", err)
	}

	// ── Seed searches with today-relative dates ──────────────────────────────
	var seededIDs []int64
	for _, fix := range fixtures {
		dep := fix.departureDate()
		ret := fix.returnDate()

		fs := model.FlightSearch{
			UserID:             owner.ID,
			Title:              fix.Title,
			CabinClass:         fix.CabinClass,
			OriginAirport:      strings.ToUpper(fix.OriginAirport),
			DestinationAirport: strings.ToUpper(fix.DestinationAirport),
			TripType:           fix.TripType,
			DirectOnly:         fix.DirectOnly == 1,
			DepartureDate:      dep,
			DepartureFlexDays:  fix.DepartureFlexDays,
			ReturnDate:         ret,
			ReturnFlexDays:     fix.ReturnFlexDays,
			IncludeAirlines:    fix.IncludeAirlines,
			ExcludeAirlines:    fix.ExcludeAirlines,
			Active:             true,
		}

		created, err := repo.CreateSearch(context.Background(), fs)
		if err != nil {
			t.Fatalf("seed %q: %v", fix.Title, err)
		}
		seededIDs = append(seededIDs, created.ID)

		retStr := "(one-way)"
		if ret != nil {
			retStr = fmt.Sprintf("→ %s", ret.Format("2006-01-02"))
		}
		t.Logf("  Seeded [%d] %s: %s→%s %s %s dep:%s %s flex±%d/%d",
			created.ID, fix.Title,
			fix.OriginAirport, fix.DestinationAirport,
			fix.TripType, fix.CabinClass,
			dep.Format("2006-01-02"), retStr,
			fix.DepartureFlexDays, fix.ReturnFlexDays)
	}

	// ── Run the daily sweep ───────────────────────────────────────────────────
	svc := search.NewService(repo, notify.NewMultiplexer(), provider)

	t.Logf("Running RunDailySweep (provider=%s)…", provider.Name())
	start := time.Now()
	result, err := svc.RunDailySweep(context.Background())
	if err != nil {
		t.Fatalf("RunDailySweep: %v", err)
	}
	elapsed := time.Since(start).Round(time.Millisecond)

	t.Logf("Sweep complete in %v", elapsed)
	t.Logf("  TotalSearches : %d", result.TotalSearches)
	t.Logf("  UniqueRoutes  : %d", result.UniqueRoutes)
	t.Logf("  Improved      : %d", result.Improved)
	t.Logf("  Errors        : %d", result.Errors)

	// ── Assertions ────────────────────────────────────────────────────────────
	if result.TotalSearches != len(fixtures) {
		t.Errorf("TotalSearches: got %d, want %d", result.TotalSearches, len(fixtures))
	}

	snapshotCount := 0
	for i, id := range seededIDs {
		stats, err := repo.GetPriceStats(context.Background(), id)
		if err != nil {
			t.Errorf("GetPriceStats [%d]: %v", id, err)
			continue
		}
		fix := fixtures[i]
		route := fmt.Sprintf("%s→%s", fix.OriginAirport, fix.DestinationAirport)
		if stats.HasData {
			snapshotCount++
			t.Logf("  ✓ [%d] %s (%s): exact=$%.2f  best=$%.2f",
				id, fix.Title, route,
				float64(stats.ExactPriceCents)/100,
				float64(stats.BestPriceCents)/100)
			if stats.BestPriceCents <= 0 {
				t.Errorf("[%d] %s: BestPriceCents should be > 0", id, fix.Title)
			}
		} else {
			t.Logf("  ○ [%d] %s (%s): no prices — route has no matching offers",
				id, fix.Title, route)
		}
	}

	if snapshotCount == 0 {
		t.Error("no snapshots recorded for any search — provider may not be returning data")
	} else {
		t.Logf("%d/%d searches returned prices", snapshotCount, len(fixtures))
	}
}
