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
// single specific departure date.  Provider-specific details live in RawPayload.
type PriceResult struct {
	Currency        string
	TotalPriceCents int
	ObservedAt      time.Time
	Provider        string
	DeepLink        string
	// FlightDate is the specific departure date this price applies to
	// (yyyy-MM-dd). For flex searches the service calls FetchPrice once per
	// date in the window; the provider always receives — and prices — exactly
	// the date it is given.
	FlightDate string
	RawPayload map[string]any
}

// WindowPrice is one date/price entry inside a flex-date window result.
type WindowPrice struct {
	FlightDate      string `json:"flightDate"`       // "2026-10-13"
	PriceCents      int    `json:"priceCents"`
	Currency        string `json:"currency"`
	IsExactDate     bool   `json:"isExactDate"`      // true = the originally requested date
	IsLowestInWindow bool  `json:"isLowestInWindow"` // true = cheapest in the window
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
	// field (e.g. "amadeus", "mock").
	Name() string
}

// ─── Factory ─────────────────────────────────────────────────────────────────

// NewProvider reads FLIGHT_PROVIDER from cfg and returns the appropriate
// implementation.  Returns an error if required credentials are missing.
func NewProvider(cfg config.Config) (Provider, error) {
	switch cfg.FlightProvider {
	case "mock", "":
		return NewMockProvider(), nil

	case "amadeus":
		if cfg.AmadeusClientID == "" || cfg.AmadeusClientSecret == "" {
			return nil, errors.New(
				"AMADEUS_CLIENT_ID and AMADEUS_CLIENT_SECRET are required when FLIGHT_PROVIDER=amadeus")
		}
		baseURL := cfg.AmadeusBaseURL
		if baseURL == "" {
			baseURL = "https://test.api.amadeus.com" // sandbox by default
		}
		return NewAmadeusProvider(cfg.AmadeusClientID, cfg.AmadeusClientSecret, baseURL), nil

	default:
		return nil, fmt.Errorf("unknown FLIGHT_PROVIDER %q — valid values: mock, amadeus", cfg.FlightProvider)
	}
}
