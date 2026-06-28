package search

import (
	"context"
	"errors"
	"fmt"
	"time"

	"flightscan/apps/api/internal/config"
	"flightscan/apps/api/internal/model"
)

// ─── PriceResult ─────────────────────────────────────────────────────────────

// PriceResult is the normalised data returned by any flights provider for a
// single specific departure/return date combination.
type PriceResult struct {
	Currency        string
	TotalPriceCents int
	ObservedAt      time.Time
	Provider        string
	DeepLink        string
	// FlightDate is the specific departure date (yyyy-MM-dd).
	FlightDate string
	// ReturnDate is the specific return date (yyyy-MM-dd); empty for one-way.
	ReturnDate string
	RawPayload map[string]any
}

// ─── Provider interface ───────────────────────────────────────────────────────

// Provider is the single seam between the FlightScan business logic and any
// external flights-pricing engine.  Swap providers by changing FLIGHT_PROVIDER
// in the environment; no other code needs to change.
type Provider interface {
	// FetchPrice returns the best available price for the given search.
	// Implementations are responsible for respecting CabinClass, TripType,
	// DirectOnly, IncludeAirlines, ExcludeAirlines, and the departure/return
	// dates.  Flex-date expansion (DepartureFlexDays, ReturnFlexDays) is
	// handled by the caller: the provider sees the specific date to query.
	FetchPrice(ctx context.Context, search model.FlightSearch) (PriceResult, error)

	// Name returns the short identifier stored in each snapshot's Provider
	// field (e.g. "duffel", "rapidapi", "mock").
	Name() string
}

// ─── Factory ─────────────────────────────────────────────────────────────────

// NewProvider reads FLIGHT_PROVIDER from cfg and returns the appropriate
// implementation.  Returns an error if required credentials are missing.
//
// Valid values for FLIGHT_PROVIDER:
//   - "mock"     — random prices for development/testing (default)
//   - "duffel"   — Duffel Self-Service API (requires DUFFEL_API_KEY)
//   - "rapidapi" — Any RapidAPI flight search (requires RAPIDAPI_KEY + RAPIDAPI_HOST)
//                  Default host: aerodatabox.p.rapidapi.com
func NewProvider(cfg config.Config) (Provider, error) {
	switch cfg.FlightProvider {
	case "mock", "":
		return NewMockProvider(), nil

	case "duffel":
		if cfg.DuffelAPIKey == "" {
			return nil, errors.New(
				"DUFFEL_API_KEY is required when FLIGHT_PROVIDER=duffel")
		}
		baseURL := cfg.DuffelBaseURL
		if baseURL == "" {
			baseURL = "https://api.duffel.com"
		}
		return NewDuffelProvider(cfg.DuffelAPIKey, baseURL), nil

	case "rapidapi":
		if cfg.RapidAPIKey == "" {
			return nil, errors.New(
				"RAPIDAPI_KEY is required when FLIGHT_PROVIDER=rapidapi")
		}
		host := cfg.RapidAPIHost
		if host == "" {
			host = "aerodatabox.p.rapidapi.com" // default: AeroDataBox
		}
		baseURL := cfg.RapidAPIBaseURL
		if baseURL == "" {
			baseURL = "https://" + host
		}
		return NewRapidAPIProvider(cfg.RapidAPIKey, host, baseURL), nil

	default:
		return nil, fmt.Errorf("unknown FLIGHT_PROVIDER %q — valid values: mock, duffel, rapidapi", cfg.FlightProvider)
	}
}
