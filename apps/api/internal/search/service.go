package search

import (
	"context"
	"fmt"
	"log"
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
	provider Provider
}

func NewService(repo *db.Repository, notifier *notify.Multiplexer, provider Provider) *Service {
	return &Service{repo: repo, notifier: notifier, provider: provider}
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

// ─── RunResult ────────────────────────────────────────────────────────────────

// RunResult is returned when a single search is run on-demand from the API.
type RunResult struct {
	SearchID        int64               `json:"searchId"`
	PriceImproved   bool                `json:"priceImproved"`
	CurrentSnapshot model.PriceSnapshot `json:"currentSnapshot"`
	BestSnapshot    *model.PriceSnapshot `json:"bestSnapshot,omitempty"`
	Summary         string              `json:"summary"`
}

// ─── SweepResult ─────────────────────────────────────────────────────────────

// SweepResult summarises one execution of RunDailySweep.
type SweepResult struct {
	TotalSearches int
	UniqueRoutes  int
	Improved      int
	Errors        int
}

// ─── Flex-date expansion ──────────────────────────────────────────────────────

// flightDates returns all departure dates to query for a given search.
// For flex=0 this is just the departure date itself.
func flightDates(fs model.FlightSearch) []time.Time {
	center := fs.DepartureDate
	flex := fs.DepartureFlexDays
	var dates []time.Time
	for offset := -flex; offset <= flex; offset++ {
		d := center.AddDate(0, 0, offset)
		// Skip impossible round-trip combos where return would precede departure.
		if fs.ReturnDate != nil {
			ret := fs.ReturnDate.AddDate(0, 0, offset)
			if !ret.After(d) {
				continue
			}
		}
		dates = append(dates, d)
	}
	if len(dates) == 0 {
		dates = append(dates, center)
	}
	return dates
}

// fetchAllDates queries the provider for every date in the flex window and
// returns one PriceResult per date, each tagged with its FlightDate.
// For non-flex searches (FlexDays==0) this is a single call.
func (s *Service) fetchAllDates(ctx context.Context, fs model.FlightSearch) ([]PriceResult, error) {
	dates := flightDates(fs)
	results := make([]PriceResult, 0, len(dates))
	centerDate := fs.DepartureDate.Format("2006-01-02")

	for _, dep := range dates {
		// Build a search struct for this specific date.
		specific := fs
		specific.DepartureDate = dep
		if fs.ReturnDate != nil {
			offset := dep.Sub(fs.DepartureDate)
			ret := fs.ReturnDate.Add(offset)
			specific.ReturnDate = &ret
		}

		pr, err := s.provider.FetchPrice(ctx, specific)
		if err != nil {
			log.Printf("fetchAllDates: %s→%s on %s: %v",
				fs.OriginAirport, fs.DestinationAirport, dep.Format("2006-01-02"), err)
			continue
		}
		pr.FlightDate = dep.Format("2006-01-02")
		_ = centerDate // used below for clarity
		results = append(results, pr)
	}

	if len(results) == 0 {
		return nil, fmt.Errorf("no prices returned for %s→%s", fs.OriginAirport, fs.DestinationAirport)
	}
	return results, nil
}

// bestResult returns the PriceResult with the lowest TotalPriceCents.
func bestResult(results []PriceResult) PriceResult {
	best := results[0]
	for _, r := range results[1:] {
		if r.TotalPriceCents < best.TotalPriceCents {
			best = r
		}
	}
	return best
}

// ─── RunSearch (on-demand) ────────────────────────────────────────────────────

// RunSearch fetches prices for all dates in the flex window and records one
// snapshot per date. Returns a RunResult based on the best price found.
func (s *Service) RunSearch(ctx context.Context, searchID int64) (RunResult, error) {
	searchItem, err := s.repo.GetSearch(ctx, searchID)
	if err != nil {
		return RunResult{}, err
	}

	previousBest, err := s.repo.BestSnapshot(ctx, searchID)
	if err != nil {
		return RunResult{}, err
	}

	prices, err := s.fetchAllDates(ctx, searchItem)
	if err != nil {
		return RunResult{}, fmt.Errorf("fetch price: %w", err)
	}

	// Store one snapshot per flight date.
	for _, pr := range prices {
		snap := priceToSnapshot(searchItem.ID, pr)
		if err := s.repo.RecordSnapshot(ctx, snap); err != nil {
			return RunResult{}, err
		}
	}

	best := bestResult(prices)
	bestSnap := priceToSnapshot(searchItem.ID, best)

	result := RunResult{
		SearchID:        searchID,
		CurrentSnapshot: bestSnap,
		BestSnapshot:    previousBest,
		Summary: fmt.Sprintf("Observed %s %s → %s at $%.2f",
			searchItem.CabinClass, searchItem.OriginAirport,
			searchItem.DestinationAirport, float64(best.TotalPriceCents)/100),
	}

	if previousBest == nil || best.TotalPriceCents < previousBest.TotalPriceCents {
		result.PriceImproved = true
		summary, err := s.notifyImprovement(ctx, searchItem, bestSnap, previousBest)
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

	log.Printf("daily sweep: %d active searches → %d unique routes via %s",
		result.TotalSearches, result.UniqueRoutes, s.provider.Name())

	// ── One multi-date fetch per unique route ─────────────────────────────────
	for key, group := range groups {
		// Use first search in the group as the template for date expansion.
		prices, err := s.fetchAllDates(ctx, group[0])
		if err != nil {
			log.Printf("daily sweep: fetch failed %s→%s (%s): %v",
				key.Origin, key.Destination, key.CabinClass, err)
			result.Errors++
			continue
		}
		best := bestResult(prices)

		// Distribute all per-date snapshots to every search sharing this key.
		for _, fs := range group {
			for _, pr := range prices {
				snap := priceToSnapshot(fs.ID, pr)
				if err := s.repo.RecordSnapshot(ctx, snap); err != nil {
					log.Printf("daily sweep: record snapshot searchID=%d date=%s: %v",
						fs.ID, pr.FlightDate, err)
					result.Errors++
				}
			}

			previousBest, err := s.repo.BestSnapshot(ctx, fs.ID)
			if err != nil {
				log.Printf("daily sweep: best snapshot searchID=%d: %v", fs.ID, err)
				result.Errors++
				continue
			}

			bestSnap := priceToSnapshot(fs.ID, best)
			if previousBest == nil || best.TotalPriceCents < previousBest.TotalPriceCents {
				result.Improved++
				if _, err := s.notifyImprovement(ctx, fs, bestSnap, previousBest); err != nil {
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
		FlightDate:      p.FlightDate,
		RawPayload:      p.RawPayload,
	}
}

func buildImprovementSummary(fs model.FlightSearch, snapshot model.PriceSnapshot, previousBest *model.PriceSnapshot) string {
	cabin := strings.ToTitle(fs.CabinClass[:1]) + fs.CabinClass[1:]
	parts := []string{
		fmt.Sprintf("%s %s → %s now $%.2f",
			cabin, fs.OriginAirport, fs.DestinationAirport,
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
