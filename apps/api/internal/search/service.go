package search

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"flightscan/apps/api/internal/db"
	"flightscan/apps/api/internal/model"
	"flightscan/apps/api/internal/money"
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
	FareSubtype       string
	TripType          string
	DirectOnly        bool
	DepartureDate     string // yyyy-MM-dd
	DepartureFlexDays int
	ReturnDate        string // yyyy-MM-dd, empty for one-way
	ReturnFlexDays    int
	IncludeAirlines   string // sorted, pipe-separated
	ExcludeAirlines   string // sorted, pipe-separated
}

// fareSubtypeKey normalises "" to "any" so legacy rows (created before the
// fare_subtype column existed) share a dedup group with explicit-any searches.
func fareSubtypeKey(s string) string {
	if s == "" {
		return "any"
	}
	return s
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
		FareSubtype:       fareSubtypeKey(s.FareSubtype),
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

// DatePair is one specific (departure, optional-return) combination to price.
type DatePair struct {
	Departure time.Time
	Return    *time.Time // nil for one-way
}

// allDateCombinations returns the full Cartesian product of departure ×
// return date offsets.  For one-way searches only the departure varies.
// Combinations where the return date ≤ departure are excluded.
func allDateCombinations(fs model.FlightSearch) []DatePair {
	var pairs []DatePair
	for depOff := -fs.DepartureFlexDays; depOff <= fs.DepartureFlexDays; depOff++ {
		dep := fs.DepartureDate.AddDate(0, 0, depOff)

		if fs.TripType == "round_trip" && fs.ReturnDate != nil {
			for retOff := -fs.ReturnFlexDays; retOff <= fs.ReturnFlexDays; retOff++ {
				ret := fs.ReturnDate.AddDate(0, 0, retOff)
				if ret.After(dep) {
					r := ret
					pairs = append(pairs, DatePair{Departure: dep, Return: &r})
				}
			}
		} else {
			pairs = append(pairs, DatePair{Departure: dep})
		}
	}
	if len(pairs) == 0 {
		pairs = append(pairs, DatePair{Departure: fs.DepartureDate, Return: fs.ReturnDate})
	}
	return pairs
}

// fetchAllDates queries the provider for every (departure, return) combination
// in the flex window and returns one PriceResult per valid pair.
func (s *Service) fetchAllDates(ctx context.Context, fs model.FlightSearch) ([]PriceResult, error) {
	pairs := allDateCombinations(fs)
	results := make([]PriceResult, 0, len(pairs))

	for _, pair := range pairs {
		specific := fs
		specific.DepartureDate = pair.Departure
		specific.ReturnDate = pair.Return

		pr, err := s.provider.FetchPrice(ctx, specific)
		if err != nil {
			dep := pair.Departure.Format("2006-01-02")
			ret := ""
			if pair.Return != nil {
				ret = " / " + pair.Return.Format("2006-01-02")
			}
			log.Printf("fetchAllDates: %s→%s %s%s: %v",
				fs.OriginAirport, fs.DestinationAirport, dep, ret, err)
			continue
		}
		pr.FlightDate = pair.Departure.Format("2006-01-02")
		if pair.Return != nil {
			pr.ReturnDate = pair.Return.Format("2006-01-02")
		}
		results = append(results, pr)
	}

	if len(results) == 0 {
		return nil, fmt.Errorf("%w: %s→%s — check airline/direct filters or try different dates",
			ErrNoOffers, fs.OriginAirport, fs.DestinationAirport)
	}
	return results, nil
}

// ProviderName returns the name of the configured flight provider (e.g. "mock", "duffel").
func (s *Service) ProviderName() string { return s.provider.Name() }

// RecordSweep persists a SweepResult to the sweeps history table.
func (s *Service) RecordSweep(ctx context.Context, result SweepResult) {
	rec := model.SweepRecord{
		RanAt:         time.Now().UTC(),
		TotalSearches: result.TotalSearches,
		UniqueRoutes:  result.UniqueRoutes,
		Improved:      result.Improved,
		Errors:        result.Errors,
	}
	if err := s.repo.RecordSweep(ctx, rec); err != nil {
		log.Printf("RecordSweep: %v", err)
	}
}

// ErrNoOffers is returned by fetchAllDates when the provider found no flights
// for any date in the search window (e.g. the route doesn't exist, all results
// were filtered out by airline/direct-only constraints, or the dates are too
// far in the future).  Callers treat this differently from a real provider error.
var ErrNoOffers = errors.New("no offers found")

// ─── Exact + best helpers ─────────────────────────────────────────────────────

// sweepPrices holds the two results we store per run.
type sweepPrices struct {
	Exact *PriceResult // price for the originally requested dates (nil if not found in window)
	Best  PriceResult  // cheapest combination found
}

// classifyResults separates the all-combinations result into the exact-dates
// price and the cheapest price.
func classifyResults(prices []PriceResult, fs model.FlightSearch) sweepPrices {
	exactDep := fs.DepartureDate.Format("2006-01-02")
	exactRet := ""
	if fs.ReturnDate != nil {
		exactRet = fs.ReturnDate.Format("2006-01-02")
	}

	best := prices[0]
	var exact *PriceResult
	for _, pr := range prices {
		if pr.TotalPriceCents < best.TotalPriceCents {
			best = pr
		}
		if pr.FlightDate == exactDep && pr.ReturnDate == exactRet {
			p := pr
			exact = &p
		}
	}
	return sweepPrices{Exact: exact, Best: best}
}

// recordPair stores at most two snapshots: one for the exact dates and one for
// the best combination.  If the cheapest happens to fall on the exact dates,
// we still store both records so the two time-series can be queried separately.
func (s *Service) recordPair(ctx context.Context, searchID int64, sp sweepPrices) error {
	if sp.Exact != nil {
		if err := s.repo.RecordSnapshot(ctx, priceToSnapshot(searchID, *sp.Exact, "exact")); err != nil {
			return err
		}
	}
	return s.repo.RecordSnapshot(ctx, priceToSnapshot(searchID, sp.Best, "best"))
}

// ─── RunSearch (on-demand) ────────────────────────────────────────────────────

// RunSearch searches ALL date combinations in the flex window, stores exactly
// 2 snapshots (exact dates + cheapest combo), and returns the best price found.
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
		if errors.Is(err, ErrNoOffers) {
			// No flights found for these parameters — not a server error.
			// Return a result so the UI shows the reason rather than "500".
			return RunResult{
				SearchID:      searchID,
				PriceImproved: false,
				Summary: fmt.Sprintf("No flights found for %s→%s on the searched dates/filters",
					searchItem.OriginAirport, searchItem.DestinationAirport),
			}, nil
		}
		return RunResult{}, fmt.Errorf("fetch price: %w", err)
	}

	sp := classifyResults(prices, searchItem)
	if err := s.recordPair(ctx, searchItem.ID, sp); err != nil {
		return RunResult{}, err
	}

	bestSnap := priceToSnapshot(searchItem.ID, sp.Best, "best")
	result := RunResult{
		SearchID:        searchID,
		CurrentSnapshot: bestSnap,
		BestSnapshot:    previousBest,
		Summary: fmt.Sprintf("Observed %s %s → %s at %s",
			searchItem.CabinClass, searchItem.OriginAirport,
			searchItem.DestinationAirport, money.FormatCents(sp.Best.TotalPriceCents)),
	}

	if previousBest == nil || sp.Best.TotalPriceCents < previousBest.TotalPriceCents {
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

// RunDailySweep fetches all date combinations for every active search,
// deduplicating by SearchKey so each unique route is only queried once.
// Stores exactly 2 snapshots per search per run: 'exact' and 'best'.
func (s *Service) RunDailySweep(ctx context.Context) (SweepResult, error) {
	searches, err := s.repo.ActiveSearches(ctx)
	if err != nil {
		return SweepResult{}, fmt.Errorf("load active searches: %w", err)
	}

	groups := make(map[SearchKey][]model.FlightSearch)
	for _, fs := range searches {
		groups[keyFor(fs)] = append(groups[keyFor(fs)], fs)
	}

	result := SweepResult{
		TotalSearches: len(searches),
		UniqueRoutes:  len(groups),
	}

	log.Printf("daily sweep: %d active searches → %d unique routes via %s",
		result.TotalSearches, result.UniqueRoutes, s.provider.Name())

	for key, group := range groups {
		prices, err := s.fetchAllDates(ctx, group[0])
		if err != nil {
			if errors.Is(err, ErrNoOffers) {
				log.Printf("daily sweep: no offers %s→%s (%s) — skipping",
					key.Origin, key.Destination, key.CabinClass)
			} else {
				log.Printf("daily sweep: fetch failed %s→%s (%s): %v",
					key.Origin, key.Destination, key.CabinClass, err)
				result.Errors++
			}
			continue
		}

		// Classify once; apply to every search sharing this key.
		sp := classifyResults(prices, group[0])

		for _, fs := range group {
			if err := s.recordPair(ctx, fs.ID, sp); err != nil {
				log.Printf("daily sweep: record searchID=%d: %v", fs.ID, err)
				result.Errors++
				continue
			}

			previousBest, err := s.repo.BestSnapshot(ctx, fs.ID)
			if err != nil {
				log.Printf("daily sweep: best snapshot searchID=%d: %v", fs.ID, err)
				result.Errors++
				continue
			}

			bestSnap := priceToSnapshot(fs.ID, sp.Best, "best")
			if previousBest == nil || sp.Best.TotalPriceCents < previousBest.TotalPriceCents {
				result.Improved++
				if _, err := s.notifyImprovement(ctx, fs, bestSnap, previousBest); err != nil {
					log.Printf("daily sweep: notify searchID=%d: %v", fs.ID, err)
					result.Errors++
				}
			}
		}
	}

	log.Printf("daily sweep done: %d improved, %d errors", result.Improved, result.Errors)

	// Event-log retention: drop audit events older than one year. Piggybacks
	// on the sweep so it runs at least daily without its own scheduler.
	if n, err := s.repo.PurgeOldEvents(ctx, 365*24*time.Hour); err != nil {
		log.Printf("daily sweep: purge old events: %v", err)
	} else if n > 0 {
		log.Printf("daily sweep: purged %d event-log entries older than one year", n)
	}

	return result, nil
}

// LogEvent appends to the audit event log; see db.Repository.LogEvent.
func (s *Service) LogEvent(ctx context.Context, e model.Event) {
	s.repo.LogEvent(ctx, e)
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

func priceToSnapshot(searchID int64, p PriceResult, snapshotType string) model.PriceSnapshot {
	var retDate *string
	if p.ReturnDate != "" {
		s := p.ReturnDate
		retDate = &s
	}
	return model.PriceSnapshot{
		SearchID:        searchID,
		Currency:        p.Currency,
		TotalPriceCents: p.TotalPriceCents,
		ObservedAt:      p.ObservedAt,
		Provider:        p.Provider,
		DeepLink:        p.DeepLink,
		FlightDate:      p.FlightDate,
		ReturnDate:      retDate,
		SnapshotType:    snapshotType,
		RawPayload:      p.RawPayload,
	}
}

func buildImprovementSummary(fs model.FlightSearch, snapshot model.PriceSnapshot, previousBest *model.PriceSnapshot) string {
	cabin := strings.ToTitle(fs.CabinClass[:1]) + fs.CabinClass[1:]
	parts := []string{
		fmt.Sprintf("%s %s → %s now %s",
			cabin, fs.OriginAirport, fs.DestinationAirport,
			money.FormatCents(snapshot.TotalPriceCents)),
	}
	if previousBest != nil {
		parts = append(parts, fmt.Sprintf("was %s", money.FormatCents(previousBest.TotalPriceCents)))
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
