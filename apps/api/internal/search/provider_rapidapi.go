package search

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"flightscan/apps/api/internal/model"
)

// ─── RapidAPI provider (AeroDataBox default) ─────────────────────────────────
//
// Docs:    https://rapidapi.com/aedbx-aedbx/api/aerodatabox
// Auth:    X-RapidAPI-Key + X-RapidAPI-Host request headers
//
// Required env vars:
//   RAPIDAPI_KEY      — from https://rapidapi.com (your account API key)
//   RAPIDAPI_HOST     — default: aerodatabox.p.rapidapi.com
//   RAPIDAPI_BASE_URL — default: https://aerodatabox.p.rapidapi.com
//
// AeroDataBox returns live flight and schedule data.  The endpoint used here
// fetches available flights between two airports on a given date and extracts
// the cheapest published fare.  Adjust parseOffers() if your specific
// RapidAPI plan exposes a different response shape.

// ─── RapidAPIProvider ────────────────────────────────────────────────────────

type RapidAPIProvider struct {
	apiKey     string
	host       string   // X-RapidAPI-Host header value
	baseURL    string
	httpClient *http.Client
}

func NewRapidAPIProvider(apiKey, host, baseURL string) *RapidAPIProvider {
	return &RapidAPIProvider{
		apiKey:     apiKey,
		host:       host,
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

func (r *RapidAPIProvider) Name() string { return "rapidapi" }

// FetchPrice queries the configured RapidAPI endpoint for flight prices between
// the two airports on the departure date specified in fs.DepartureDate.
func (r *RapidAPIProvider) FetchPrice(ctx context.Context, fs model.FlightSearch) (PriceResult, error) {
	departureDate := fs.DepartureDate.Format("2006-01-02")
	returnDate := ""
	if fs.ReturnDate != nil {
		returnDate = fs.ReturnDate.Format("2006-01-02")
	}

	// ── Build query ──────────────────────────────────────────────────────────
	// AeroDataBox: GET /flights/routes/{departureIcao}/{arrivalIcao}
	// with date as a query parameter.
	//
	// Swap the path below if your RapidAPI plan uses a different endpoint.
	q := url.Values{}
	q.Set("departureDate", departureDate)
	if returnDate != "" {
		q.Set("returnDate", returnDate)
	}
	q.Set("cabinClass", cabinClassForRapidAPI(fs.CabinClass))
	q.Set("adults", "1")
	q.Set("currency", "USD")

	endpoint := fmt.Sprintf("%s/flights/routes/%s/%s?%s",
		r.baseURL,
		url.PathEscape(fs.OriginAirport),
		url.PathEscape(fs.DestinationAirport),
		q.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return PriceResult{}, fmt.Errorf("rapidapi request: %w", err)
	}
	req.Header.Set("X-RapidAPI-Key", r.apiKey)
	req.Header.Set("X-RapidAPI-Host", r.host)
	req.Header.Set("Accept", "application/json")

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return PriceResult{}, fmt.Errorf("rapidapi http: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return PriceResult{}, fmt.Errorf("rapidapi HTTP %d: %s",
			resp.StatusCode, truncateBody(body, 300))
	}

	// ── Parse response ────────────────────────────────────────────────────────
	priceCents, rawPayload, err := parseRapidAPIOffers(body, fs)
	if err != nil {
		return PriceResult{}, fmt.Errorf("rapidapi parse: %w", err)
	}
	if priceCents == 0 {
		return PriceResult{}, fmt.Errorf("rapidapi: no price found for %s→%s on %s",
			fs.OriginAirport, fs.DestinationAirport, departureDate)
	}

	deepLink := fmt.Sprintf(
		"https://rapidapi.com/search?from=%s&to=%s&date=%s",
		fs.OriginAirport, fs.DestinationAirport, departureDate)

	return PriceResult{
		Currency:        "USD",
		TotalPriceCents: priceCents,
		ObservedAt:      time.Now().UTC(),
		Provider:        r.Name(),
		DeepLink:        deepLink,
		FlightDate:      departureDate,
		ReturnDate:      returnDate,
		RawPayload:      rawPayload,
	}, nil
}

// ─── Response parsing ─────────────────────────────────────────────────────────

// parseRapidAPIOffers extracts the cheapest price from the raw JSON body.
//
// AeroDataBox's route flights response looks like:
//
//	{
//	  "departures": [
//	    {
//	      "number": "UA123",
//	      "airline": { "iata": "UA", "name": "United Airlines" },
//	      "departure": { "scheduledTimeLocal": "..." },
//	      "arrival":   { "scheduledTimeLocal": "..." }
//	    }
//	  ]
//	}
//
// AeroDataBox is a schedule/data API — it does not return fare prices directly.
// If you switch to a RapidAPI that returns fares (e.g. a Skyscanner or
// Booking.com flight search API), replace this function with one that parses
// the fare fields from that API's response.
//
// For now this function returns 0 so the provider reports "no price found",
// which will surface as an error in the logs.  Implement the parsing below
// once you have a RapidAPI subscription that returns fare data.
func parseRapidAPIOffers(body []byte, fs model.FlightSearch) (priceCents int, raw map[string]any, err error) {
	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		return 0, nil, fmt.Errorf("unmarshal: %w", err)
	}

	// ── TODO: Replace this section with your specific API's price extraction ──
	//
	// Example for an API that returns:  {"offers": [{"price": "523.40", ...}]}
	//
	//   offers, _ := parsed["offers"].([]any)
	//   best := math.MaxFloat64
	//   for _, o := range offers {
	//       offer := o.(map[string]any)
	//       priceStr, _ := offer["price"].(string)
	//       var p float64
	//       fmt.Sscanf(priceStr, "%f", &p)
	//       if p < best { best = p }
	//   }
	//   if best < math.MaxFloat64 {
	//       return int(math.Round(best * 100)), parsed, nil
	//   }
	//
	// ─────────────────────────────────────────────────────────────────────────
	_ = math.MaxFloat64 // keep import used until real parsing is implemented

	return 0, parsed, nil
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

var rapidAPICabinClass = map[string]string{
	"economy":  "economy",
	"plus":     "premium_economy",
	"business": "business",
	"first":    "first",
}

func cabinClassForRapidAPI(cls string) string {
	if v, ok := rapidAPICabinClass[cls]; ok {
		return v
	}
	return "economy"
}

func truncateBody(b []byte, n int) string {
	s := string(b)
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
