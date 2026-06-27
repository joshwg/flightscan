package search

import (
	"context"
	"fmt"
	"log"
	"math/rand/v2"
	"sort"
	"strings"
	"time"

	"flightscan/apps/api/internal/db"
	"flightscan/apps/api/internal/model"
	"flightscan/apps/api/internal/notify"
)

// ─── Service ──────────────────────────────────────────────────────────────────

type Service struct {
	repo     *db.Repository
	notifier *notify.Multiplexer
}

func NewService(repo *db.Repository, notifier *notify.Multiplexer) *Service {
	return &Service{repo: repo, notifier: notifier}
}

// ─── SearchKey ────────────────────────────────────────────────────────────────

// SearchKey captures every parameter that affects what is asked of the flights
// provider. Two FlightSearch records with the same key are deduplicated during
// the daily sweep — the provider is queried once and the result shared.
type SearchKey struct {
	Origin            string
	Destination       string
	CabinClass        string
	TripType          string
	DirectOnly        bool
	DepartureDate     string // yyyy-MM-dd
	DepartureFlexDays int
	ReturnDate        string // yyyy-MM-dd, empty for one-way
	ReturnFlexDays    int
	IncludeAirlines   string // sorted, pipe-separated
	ExcludeAirlines   string // sorted, pipe-separated
}

func keyFor(s model.FlightSearch) SearchKey {
	sortJoin := func(codes []string) string {
		cp := append([]string(nil), codes...)
		sort.Strings(cp)
		return strings.Join(cp, "|")
	}
	retDate := ""
	retFlex := 0
	if s.ReturnDate != nil {
		retDate = s.ReturnDate.Format("2006-01-02")
		retFlex = s.ReturnFlexDays
	}
	return SearchKey{
		Origin:            s.OriginAirport,
		Destination:       s.DestinationAirport,
		CabinClass:        s.CabinClass,
		TripType:          s.TripType,
		DirectOnly:        s.DirectOnly,
		DepartureDate:     s.DepartureDate.Format("2006-01-02"),
		DepartureFlexDays: s.DepartureFlexDays,
		ReturnDate:        retDate,
		ReturnFlexDays:    retFlex,
		IncludeAirlines:   sortJoin(s.IncludeAirlines),
		ExcludeAirlines:   sortJoin(s.ExcludeAirlines),
	}
}

// ─── PriceResult ─────────────────────────────────────────────────────────────

// PriceResult is the raw data returned by the flights provider for one query.
// It is independent of which FlightSearch triggered it.
type PriceResult struct {
	Currency        string
	TotalPriceCents int
	ObservedAt      time.Time
	Provider        string
	DeepLink        string
	RawPayload      map[string]any
}

// fetchPrice queries the flights provider for the given search.
// Replace the body of this function when wiring a real provider.
func (s *Service) fetchPrice(_ context.Context, template model.FlightSearch) (PriceResult, error) {
	return mockFetch(template), nil
}

// ─── RunResult ────────────────────────────────────────────────────────────────

// RunResult is returned when a single search is run on-demand from the API.
type RunResult struct {
	SearchID        int64                `json:"searchId"`
	PriceImproved   bool                 `json:"priceImproved"`
	CurrentSnapshot model.PriceSnapshot  `json:"currentSnapshot"`
	BestSnapshot    *model.PriceSnapshot `json:"bestSnapshot,omitempty"`
	Summary         string               `json:"summary"`
}

// ─── SweepResult ─────────────────────────────────────────────────────────────

// SweepResult summarises one execution of RunDailySweep.
type SweepResult struct {
	TotalSearches int
	UniqueRoutes  int
	Improved      int
	Errors        int
}

// ─── RunSearch (on-demand) ────────────────────────────────────────────────────

// RunSearch fetches a fresh price for a single tracked search and records the
// snapshot. Used by the manual "Run" button in the UI.
func (s *Service) RunSearch(ctx context.Context, searchID int64) (RunResult, error) {
	searchItem, err := s.repo.GetSearch(ctx, searchID)
	if err != nil {
		return RunResult{}, err
	}

	previousBest, err := s.repo.BestSnapshot(ctx, searchID)
	if err != nil {
		return RunResult{}, err
	}

	price, err := s.fetchPrice(ctx, searchItem)
	if err != nil {
		return RunResult{}, fmt.Errorf("fetch price: %w", err)
	}

	snapshot := priceToSnapshot(searchItem.ID, price)
	if err := s.repo.RecordSnapshot(ctx, snapshot); err != nil {
		return RunResult{}, err
	}

	result := RunResult{
		SearchID:        searchID,
		CurrentSnapshot: snapshot,
		BestSnapshot:    previousBest,
		Summary: fmt.Sprintf("Observed %s %s → %s at $%.2f",
			searchItem.CabinClass, searchItem.OriginAirport,
			searchItem.DestinationAirport, float64(snapshot.TotalPriceCents)/100),
	}

	if previousBest == nil || snapshot.TotalPriceCents < previousBest.TotalPriceCents {
		result.PriceImproved = true
		summary, err := s.notifyImprovement(ctx, searchItem, snapshot, previousBest)
		if err != nil {
			return RunResult{}, err
		}
		result.Summary = summary
	}

	return result, nil
}

// ─── RunDailySweep (batch, deduplicated) ─────────────────────────────────────

// RunDailySweep fetches prices for all active searches, deduplicating so that
// searches with identical parameters make only one provider call.
// The daily run hour is controlled by the DAILY_SEARCH_HOUR env var (UTC).
func (s *Service) RunDailySweep(ctx context.Context) (SweepResult, error) {
	searches, err := s.repo.ActiveSearches(ctx)
	if err != nil {
		return SweepResult{}, fmt.Errorf("load active searches: %w", err)
	}

	// ── Group by SearchKey (deduplicate) ──────────────────────────────────────
	groups := make(map[SearchKey][]model.FlightSearch)
	for _, fs := range searches {
		k := keyFor(fs)
		groups[k] = append(groups[k], fs)
	}

	result := SweepResult{
		TotalSearches: len(searches),
		UniqueRoutes:  len(groups),
	}

	log.Printf("daily sweep: %d active searches → %d unique routes",
		result.TotalSearches, result.UniqueRoutes)

	// ── One fetch per unique route ─────────────────────────────────────────────
	for key, group := range groups {
		price, err := s.fetchPrice(ctx, group[0]) // representative search
		if err != nil {
			log.Printf("daily sweep: fetch failed %s→%s (%s): %v",
				key.Origin, key.Destination, key.CabinClass, err)
			result.Errors++
			continue
		}

		// Distribute the fetched price to every search that shares this key.
		for _, fs := range group {
			snapshot := priceToSnapshot(fs.ID, price)
			if err := s.repo.RecordSnapshot(ctx, snapshot); err != nil {
				log.Printf("daily sweep: record snapshot searchID=%d: %v", fs.ID, err)
				result.Errors++
				continue
			}

			previousBest, err := s.repo.BestSnapshot(ctx, fs.ID)
			if err != nil {
				log.Printf("daily sweep: best snapshot searchID=%d: %v", fs.ID, err)
				result.Errors++
				continue
			}

			if previousBest == nil || snapshot.TotalPriceCents < previousBest.TotalPriceCents {
				result.Improved++
				if _, err := s.notifyImprovement(ctx, fs, snapshot, previousBest); err != nil {
					log.Printf("daily sweep: notify searchID=%d: %v", fs.ID, err)
					result.Errors++
				}
			}
		}
	}

	log.Printf("daily sweep done: %d improved, %d errors", result.Improved, result.Errors)
	return result, nil
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

// notifyImprovement fires notifications and records them in the DB.
// Returns the human-readable summary string.
func (s *Service) notifyImprovement(
	ctx context.Context,
	fs model.FlightSearch,
	snapshot model.PriceSnapshot,
	previousBest *model.PriceSnapshot,
) (string, error) {
	user, err := s.repo.GetUser(ctx, fs.UserID)
	if err != nil {
		return "", fmt.Errorf("get user: %w", err)
	}

	summary := buildImprovementSummary(fs, snapshot, previousBest)

	for _, notifyErr := range s.notifier.NotifyPriceDrop(ctx, user, fs, summary) {
		return "", notifyErr
	}

	for _, channel := range notificationChannels(user) {
		if err := s.repo.CreateNotification(ctx, model.Notification{
			UserID:    user.ID,
			SearchID:  fs.ID,
			Channel:   channel,
			EventType: "price_improved",
			Message:   summary,
			SentAt:    time.Now().UTC(),
		}); err != nil {
			return "", fmt.Errorf("create notification: %w", err)
		}
	}

	return summary, nil
}

func priceToSnapshot(searchID int64, p PriceResult) model.PriceSnapshot {
	return model.PriceSnapshot{
		SearchID:        searchID,
		Currency:        p.Currency,
		TotalPriceCents: p.TotalPriceCents,
		ObservedAt:      p.ObservedAt,
		Provider:        p.Provider,
		DeepLink:        p.DeepLink,
		RawPayload:      p.RawPayload,
	}
}

func buildImprovementSummary(fs model.FlightSearch, snapshot model.PriceSnapshot, previousBest *model.PriceSnapshot) string {
	parts := []string{
		fmt.Sprintf("%s %s → %s now $%.2f",
			strings.ToTitle(fs.CabinClass[:1])+fs.CabinClass[1:],
			fs.OriginAirport, fs.DestinationAirport,
			float64(snapshot.TotalPriceCents)/100),
	}
	if previousBest != nil {
		parts = append(parts, fmt.Sprintf("was $%.2f", float64(previousBest.TotalPriceCents)/100))
	}
	parts = append(parts, snapshot.DeepLink)
	return strings.Join(parts, " | ")
}

func notificationChannels(user model.User) []string {
	var channels []string
	if user.EmailEnabled {
		channels = append(channels, "email")
	}
	if user.SMSEnabled {
		channels = append(channels, "sms")
	}
	return channels
}

// ─── Mock provider (replace with real provider) ───────────────────────────────

func mockFetch(fs model.FlightSearch) PriceResult {
	base := 18500 + rand.IntN(65000)
	switch fs.CabinClass {
	case "business":
		base += 55000
	case "first":
		base += 120000
	}
	if fs.TripType == "round_trip" {
		base *= 2
	}
	if fs.DirectOnly {
		base += 7000
	}
	return PriceResult{
		Currency:        "USD",
		TotalPriceCents: base,
		ObservedAt:      time.Now().UTC(),
		Provider:        "mock-provider",
		DeepLink:        "https://example.com/book",
		RawPayload:      map[string]any{"mock": true},
	}
}
