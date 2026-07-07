package tests

import (
	"context"
	"strings"
	"testing"
	"time"

	"flightscan/apps/api/internal/model"
	"flightscan/apps/api/internal/money"
	"flightscan/apps/api/internal/notify"
	"flightscan/apps/api/internal/search"

	_ "modernc.org/sqlite"
)

// ── money.FormatCents ──────────────────────────────────────────────────────────

func TestFormatCents(t *testing.T) {
	cases := []struct {
		cents int
		want  string
	}{
		{0, "$0.00"},
		{5, "$0.05"},
		{99, "$0.99"},
		{100, "$1.00"},
		{99999, "$999.99"},
		{100000, "$1,000.00"},
		{123456, "$1,234.56"},
		{12345678, "$123,456.78"},
		{-150000, "-$1,500.00"},
	}
	for _, c := range cases {
		if got := money.FormatCents(c.cents); got != c.want {
			t.Errorf("FormatCents(%d) = %q, want %q", c.cents, got, c.want)
		}
	}
}

// ── fixedPriceProvider ─────────────────────────────────────────────────────────

// fixedPriceProvider always returns the same price, so tests can assert on
// exact formatted output instead of the random mock provider's range.
type fixedPriceProvider struct{ cents int }

func (p fixedPriceProvider) Name() string { return "fixed" }

func (p fixedPriceProvider) FetchPrice(_ context.Context, fs model.FlightSearch) (search.PriceResult, error) {
	return search.PriceResult{
		Currency:        "USD",
		TotalPriceCents: p.cents,
		ObservedAt:      time.Now().UTC(),
		Provider:        p.Name(),
		DeepLink:        "https://example.com/book",
		FlightDate:      fs.DepartureDate.Format("2006-01-02"),
		RawPayload:      map[string]any{},
	}, nil
}

// TestRunSearchSummaryUsesCommaGroupedPrices verifies that user-facing summary
// text — shown in the web dashboard and used as the source for price-drop
// emails — renders fares of $1,000 or more with thousands separators rather
// than a bare "$1234.56".
func TestRunSearchSummaryUsesCommaGroupedPrices(t *testing.T) {
	repo := newSweepDB(t)
	svc := search.NewService(repo, notify.NewMultiplexer(), fixedPriceProvider{cents: 123456}) // $1,234.56
	user := newSweepUser(t, repo, "carol")
	s := newSearch(t, repo, user.ID, "Comma check", "ORD", "LAX", "economy")

	result, err := svc.RunSearch(context.Background(), s.ID)
	if err != nil {
		t.Fatalf("run search: %v", err)
	}

	if !strings.Contains(result.Summary, "$1,234.56") {
		t.Errorf("summary %q does not contain comma-grouped price $1,234.56", result.Summary)
	}
}
