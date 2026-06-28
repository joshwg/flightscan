package search

import (
	"context"
	"math/rand/v2"
	"time"

	"flightscan/apps/api/internal/model"
)

// MockProvider returns random prices that scale with cabin class and trip type.
// Use FLIGHT_PROVIDER=mock (the default) during development and testing.
type MockProvider struct{}

func NewMockProvider() *MockProvider { return &MockProvider{} }

func (m *MockProvider) Name() string { return "mock" }

func (m *MockProvider) FetchPrice(_ context.Context, fs model.FlightSearch) (PriceResult, error) {
	base := 18500 + rand.IntN(65000)
	switch fs.CabinClass {
	case "business":
		base += 55000
	case "first":
		base += 120000
	case "plus":
		base += 20000
	}
	if fs.TripType == "round_trip" {
		base *= 2
	}
	if fs.DirectOnly {
		base += 7000
	}
	retDate := ""
	if fs.ReturnDate != nil {
		retDate = fs.ReturnDate.Format("2006-01-02")
	}
	return PriceResult{
		Currency:        "USD",
		TotalPriceCents: base,
		ObservedAt:      time.Now().UTC(),
		Provider:        m.Name(),
		DeepLink:        "https://example.com/book",
		FlightDate:      fs.DepartureDate.Format("2006-01-02"),
		ReturnDate:      retDate,
		RawPayload:      map[string]any{"mock": true},
	}, nil
}
