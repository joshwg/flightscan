package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"flightscan/apps/api/internal/model"
)

// ─── Duffel provider ──────────────────────────────────────────────────────────
//
// Docs:    https://duffel.com/docs/api
// Auth:    Authorization: Bearer <DUFFEL_API_KEY>
// Version: Duffel-Version: v2
//
// Required env vars:
//   DUFFEL_API_KEY   — starts with duffel_test_… (sandbox) or duffel_live_… (prod)
//   DUFFEL_BASE_URL  — optional; defaults to https://api.duffel.com

var duffelCabinClass = map[string]string{
	"economy":  "economy",
	"plus":     "premium_economy",
	"business": "business",
	"first":    "first",
}

// ─── DuffelProvider ──────────────────────────────────────────────────────────

type DuffelProvider struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
}

func NewDuffelProvider(apiKey, baseURL string) *DuffelProvider {
	return &DuffelProvider{
		apiKey:     apiKey,
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (d *DuffelProvider) Name() string { return "duffel" }

// FetchPrice searches Duffel for the given search and returns the cheapest offer.
// The service layer handles flex-date expansion; this method prices one specific
// departure date (the date stored in fs.DepartureDate).
func (d *DuffelProvider) FetchPrice(ctx context.Context, fs model.FlightSearch) (PriceResult, error) {
	// ── Build the offer request payload ──────────────────────────────────────
	departureDate := fs.DepartureDate.Format("2006-01-02")

	slices := []duffelSlice{
		{Origin: fs.OriginAirport, Destination: fs.DestinationAirport, DepartureDate: departureDate},
	}
	if fs.TripType == "round_trip" && fs.ReturnDate != nil {
		slices = append(slices, duffelSlice{
			Origin:        fs.DestinationAirport,
			Destination:   fs.OriginAirport,
			DepartureDate: fs.ReturnDate.Format("2006-01-02"),
		})
	}

	cabin := duffelCabinClass[fs.CabinClass]
	if cabin == "" {
		cabin = "economy"
	}

	reqBody := duffelOfferRequest{
		Data: duffelOfferRequestData{
			Slices:       slices,
			Passengers:   []duffelPassenger{{Type: "adult"}},
			CabinClass:   cabin,
		},
	}

	// Non-stop: Duffel doesn't have a top-level param for it; we filter post-fetch.
	// If we want to hint, we could add MaxConnections but that's slice-level.

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return PriceResult{}, fmt.Errorf("marshal request: %w", err)
	}

	// ── POST /air/offer_requests?return_offers=true ───────────────────────────
	endpoint := d.baseURL + "/air/offer_requests?return_offers=true"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return PriceResult{}, err
	}
	req.Header.Set("Authorization", "Bearer "+d.apiKey)
	req.Header.Set("Duffel-Version", "v2")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return PriceResult{}, fmt.Errorf("duffel request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return PriceResult{}, fmt.Errorf("duffel HTTP %d: %s", resp.StatusCode, truncate(string(body), 300))
	}

	// ── Parse response ────────────────────────────────────────────────────────
	var offerResp duffelOfferResponse
	if err := json.Unmarshal(body, &offerResp); err != nil {
		return PriceResult{}, fmt.Errorf("duffel parse: %w", err)
	}
	if len(offerResp.Data.Offers) == 0 {
		return PriceResult{}, fmt.Errorf("duffel: no offers returned for %s→%s on %s",
			fs.OriginAirport, fs.DestinationAirport, departureDate)
	}

	offers := offerResp.Data.Offers

	// ── Filter ────────────────────────────────────────────────────────────────
	if len(fs.IncludeAirlines) > 0 {
		allowed := airlineSet(fs.IncludeAirlines)
		offers = filterOffers(offers, func(o duffelOffer) bool {
			return allowed[o.Owner.IATACode]
		})
	}
	if len(fs.ExcludeAirlines) > 0 {
		excluded := airlineSet(fs.ExcludeAirlines)
		offers = filterOffers(offers, func(o duffelOffer) bool {
			return !excluded[o.Owner.IATACode]
		})
	}
	if fs.DirectOnly {
		offers = filterOffers(offers, func(o duffelOffer) bool {
			for _, sl := range o.Slices {
				if len(sl.Segments) > 1 {
					return false
				}
			}
			return true
		})
	}

	if len(offers) == 0 {
		return PriceResult{}, fmt.Errorf("duffel: no offers after filtering %s→%s",
			fs.OriginAirport, fs.DestinationAirport)
	}

	// ── Pick cheapest ─────────────────────────────────────────────────────────
	sort.Slice(offers, func(i, j int) bool {
		return parseDuffelPrice(offers[i].TotalAmount) < parseDuffelPrice(offers[j].TotalAmount)
	})
	best := offers[0]
	cheapestCents := int(math.Round(parseDuffelPrice(best.TotalAmount) * 100))

	deepLink := fmt.Sprintf("https://app.duffel.com/searches?origin=%s&destination=%s&departure_date=%s",
		fs.OriginAirport, fs.DestinationAirport, departureDate)

	return PriceResult{
		Currency:        best.TotalCurrency,
		TotalPriceCents: cheapestCents,
		ObservedAt:      time.Now().UTC(),
		Provider:        d.Name(),
		DeepLink:        deepLink,
		RawPayload: map[string]any{
			"offerId":       best.ID,
			"airline":       best.Owner.IATACode,
			"airlineName":   best.Owner.Name,
			"departureDate": departureDate,
			"totalAmount":   best.TotalAmount,
		},
	}, nil
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func parseDuffelPrice(s string) float64 {
	var f float64
	fmt.Sscanf(s, "%f", &f)
	return f
}

func airlineSet(codes []string) map[string]bool {
	m := make(map[string]bool, len(codes))
	for _, c := range codes {
		m[strings.ToUpper(c)] = true
	}
	return m
}

func filterOffers(offers []duffelOffer, keep func(duffelOffer) bool) []duffelOffer {
	out := offers[:0]
	for _, o := range offers {
		if keep(o) {
			out = append(out, o)
		}
	}
	return out
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// ─── Duffel API types ─────────────────────────────────────────────────────────

type duffelSlice struct {
	Origin        string `json:"origin"`
	Destination   string `json:"destination"`
	DepartureDate string `json:"departure_date"`
}

type duffelPassenger struct {
	Type string `json:"type"` // "adult"
}

type duffelOfferRequestData struct {
	Slices     []duffelSlice     `json:"slices"`
	Passengers []duffelPassenger `json:"passengers"`
	CabinClass string            `json:"cabin_class"`
}

type duffelOfferRequest struct {
	Data duffelOfferRequestData `json:"data"`
}

type duffelOwner struct {
	IATACode string `json:"iata_code"`
	Name     string `json:"name"`
}

type duffelSegment struct {
	ID string `json:"id"`
}

type duffelOfferSlice struct {
	Segments []duffelSegment `json:"segments"`
}

type duffelOffer struct {
	ID            string             `json:"id"`
	TotalAmount   string             `json:"total_amount"`
	TotalCurrency string             `json:"total_currency"`
	Owner         duffelOwner        `json:"owner"`
	Slices        []duffelOfferSlice `json:"slices"`
}

type duffelOfferResponseData struct {
	ID     string        `json:"id"`
	Offers []duffelOffer `json:"offers"`
}

type duffelOfferResponse struct {
	Data duffelOfferResponseData `json:"data"`
}
