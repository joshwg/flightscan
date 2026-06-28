package tests

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"flightscan/apps/api/internal/auth"
	"flightscan/apps/api/internal/db"
	"flightscan/apps/api/internal/model"
	"flightscan/apps/api/internal/notify"
	"flightscan/apps/api/internal/search"

	_ "modernc.org/sqlite"
)

// ── Test helpers ──────────────────────────────────────────────────────────────

func newSweepDB(t *testing.T) *db.Repository {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { database.Close() })

	if err := db.Migrate(context.Background(), database); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db.NewRepository(database)
}

func newSweepUser(t *testing.T, repo *db.Repository, username string) model.User {
	t.Helper()
	hash, _ := auth.HashPassword("pw")
	u, err := repo.CreateUser(context.Background(), model.User{
		Username: username, Name: username,
		IsAdmin: false, PasswordHash: hash, Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u
}

func newSearch(t *testing.T, repo *db.Repository, userID int64, title, origin, dest, cabin string) model.FlightSearch {
	t.Helper()
	dep := time.Date(2026, 10, 14, 0, 0, 0, 0, time.UTC)
	s, err := repo.CreateSearch(context.Background(), model.FlightSearch{
		UserID:             userID,
		Title:              title,
		CabinClass:         cabin,
		OriginAirport:      origin,
		DestinationAirport: dest,
		TripType:           "one_way",
		DirectOnly:         false,
		DepartureDate:      dep,
		DepartureFlexDays:  0,
		ReturnFlexDays:     0,
		IncludeAirlines:    []string{},
		ExcludeAirlines:    []string{},
		Active:             true,
	})
	if err != nil {
		t.Fatalf("create search %q: %v", title, err)
	}
	return s
}

// ── Tests ─────────────────────────────────────────────────────────────────────

// TestSweepDeduplication: two searches with identical route/cabin share one
// fetch, producing the same price in both snapshots.
func TestSweepDeduplication(t *testing.T) {
	repo := newSweepDB(t)
	svc := search.NewService(repo, notify.NewMultiplexer(), search.NewMockProvider())
	user := newSweepUser(t, repo, "alice")

	// Identical route — different titles (title is not part of SearchKey).
	s1 := newSearch(t, repo, user.ID, "Alice ORD→LAX", "ORD", "LAX", "economy")
	s2 := newSearch(t, repo, user.ID, "Bob ORD→LAX", "ORD", "LAX", "economy")
	// Different route — must not be merged with the above.
	s3 := newSearch(t, repo, user.ID, "ORD→JFK Business", "ORD", "JFK", "business")

	result, err := svc.RunDailySweep(context.Background())
	if err != nil {
		t.Fatalf("sweep error: %v", err)
	}

	if result.TotalSearches != 3 {
		t.Errorf("TotalSearches: got %d, want 3", result.TotalSearches)
	}
	// ORD→LAX economy is one unique route; ORD→JFK business is another.
	if result.UniqueRoutes != 2 {
		t.Errorf("UniqueRoutes: got %d, want 2", result.UniqueRoutes)
	}

	// Every search must have a snapshot.
	for _, id := range []int64{s1.ID, s2.ID, s3.ID} {
		snaps, err := repo.ListSnapshots(context.Background(), id)
		if err != nil {
			t.Fatalf("list snapshots for search %d: %v", id, err)
		}
		if len(snaps) == 0 {
			t.Errorf("search %d: no snapshot recorded after sweep", id)
		}
	}

	// s1 and s2 share a key → same price from one fetch.
	snap1, _ := repo.ListSnapshots(context.Background(), s1.ID)
	snap2, _ := repo.ListSnapshots(context.Background(), s2.ID)
	if len(snap1) > 0 && len(snap2) > 0 &&
		snap1[0].TotalPriceCents != snap2[0].TotalPriceCents {
		t.Errorf("deduplicated searches got different prices (%d vs %d) — fetch ran twice",
			snap1[0].TotalPriceCents, snap2[0].TotalPriceCents)
	}
}

// TestSweepNoDedupDifferentCabin: same route but different cabin → two fetches.
func TestSweepNoDedupDifferentCabin(t *testing.T) {
	repo := newSweepDB(t)
	svc := search.NewService(repo, notify.NewMultiplexer(), search.NewMockProvider())
	user := newSweepUser(t, repo, "bob")

	newSearch(t, repo, user.ID, "Economy", "ORD", "LAX", "economy")
	newSearch(t, repo, user.ID, "Business", "ORD", "LAX", "business")
	newSearch(t, repo, user.ID, "JFK Economy", "ORD", "JFK", "economy")

	result, err := svc.RunDailySweep(context.Background())
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if result.TotalSearches != 3 {
		t.Errorf("TotalSearches: got %d, want 3", result.TotalSearches)
	}
	// All three keys are distinct.
	if result.UniqueRoutes != 3 {
		t.Errorf("UniqueRoutes: got %d, want 3 (different params)", result.UniqueRoutes)
	}
}

// TestSweepEmpty: no active searches → clean no-op.
func TestSweepEmpty(t *testing.T) {
	repo := newSweepDB(t)
	svc := search.NewService(repo, notify.NewMultiplexer(), search.NewMockProvider())

	result, err := svc.RunDailySweep(context.Background())
	if err != nil {
		t.Fatalf("sweep on empty DB: %v", err)
	}
	if result.TotalSearches != 0 || result.UniqueRoutes != 0 {
		t.Errorf("expected all zeros, got %+v", result)
	}
}

// TestSweepMultipleUsers: searches from different users with the same route
// are still deduplicated — the provider is not called per-user.
func TestSweepMultipleUsers(t *testing.T) {
	repo := newSweepDB(t)
	svc := search.NewService(repo, notify.NewMultiplexer(), search.NewMockProvider())

	u1 := newSweepUser(t, repo, "user1")
	u2 := newSweepUser(t, repo, "user2")
	u3 := newSweepUser(t, repo, "user3")

	// All three users track the same ORD→LAX economy route.
	s1 := newSearch(t, repo, u1.ID, "User1 ORD→LAX", "ORD", "LAX", "economy")
	s2 := newSearch(t, repo, u2.ID, "User2 ORD→LAX", "ORD", "LAX", "economy")
	s3 := newSearch(t, repo, u3.ID, "User3 ORD→LAX", "ORD", "LAX", "economy")

	result, err := svc.RunDailySweep(context.Background())
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if result.TotalSearches != 3 {
		t.Errorf("TotalSearches: got %d, want 3", result.TotalSearches)
	}
	// All three searches share one key → one unique route.
	if result.UniqueRoutes != 1 {
		t.Errorf("UniqueRoutes: got %d, want 1 (same route, 3 users)", result.UniqueRoutes)
	}

	// All three must have snapshots.
	for _, id := range []int64{s1.ID, s2.ID, s3.ID} {
		snaps, _ := repo.ListSnapshots(context.Background(), id)
		if len(snaps) == 0 {
			t.Errorf("user's search %d got no snapshot", id)
		}
	}

	// Prices must be identical across all three (came from one fetch).
	snap := func(id int64) int {
		snaps, _ := repo.ListSnapshots(context.Background(), id)
		if len(snaps) == 0 {
			return -1
		}
		return snaps[0].TotalPriceCents
	}
	p1, p2, p3 := snap(s1.ID), snap(s2.ID), snap(s3.ID)
	if !(p1 == p2 && p2 == p3) {
		t.Errorf("prices diverged across deduplicated searches: %d / %d / %d", p1, p2, p3)
	}
}

// TestUntilNextRunSameDay: already covered in scheduler_test.go — included here
// only to confirm the exported symbol is reachable from this package.
func TestUntilNextRunExported(t *testing.T) {
	now := time.Date(2026, 6, 26, 7, 30, 0, 0, time.UTC)
	if d := search.UntilNextRun(now, 8); d != 30*time.Minute {
		t.Errorf("got %v, want 30m", d)
	}
}
