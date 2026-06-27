package search

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync" // still needed for token cache mutex
	"time"

	"flightscan/apps/api/internal/model"
)

// ─── Amadeus Self-Service provider ───────────────────────────────────────────
//
// Docs: https://developers.amadeus.com/self-service/category/flights
//
// Required env vars:
//   AMADEUS_CLIENT_ID      — from https://developers.amadeus.com
//   AMADEUS_CLIENT_SECRET  — from https://developers.amadeus.com
//   AMADEUS_BASE_URL       — optional; defaults to https://test.api.amadeus.com
//                            Set to https://api.amadeus.com for production.

// cabinClassMap converts our cabin class names to Amadeus travelClass values.
var cabinClassMap = map[string]string{
	"economy":  "ECONOMY",
	"plus":     "PREMIUM_ECONOMY",
	"business": "BUSINESS",
	"first":    "FIRST",
}

// ─── AmadeusProvider ─────────────────────────────────────────────────────────

type AmadeusProvider struct {
	clientID     string
	clientSecret string
	baseURL      string
	httpClient   *http.Client

	// OAuth2 token cache
	mu       sync.Mutex
	token    string
	tokenExp time.Time
}

func NewAmadeusProvider(clientID, clientSecret, baseURL string) *AmadeusProvider {
	return &AmadeusProvider{
		clientID:     clientID,
		clientSecret: clientSecret,
		baseURL:      strings.TrimRight(baseURL, "/"),
		httpClient:   &http.Client{Timeout: 15 * time.Second},
	}
}

func (a *AmadeusProvider) Name() string { return "amadeus" }

// FetchPrice queries the Amadeus Flight Offers Search API and returns the
// cheapest offer found.  When DepartureFlexDays > 0 it searches each date in
// the window concurrently and returns the overall minimum.
// FetchPrice queries a single specific departure date (the date in fs.DepartureDate).
// Flex-date expansion is handled by the Service layer, which calls FetchPrice
// once per date and tags each result with its FlightDate.
func (a *AmadeusProvider) FetchPrice(ctx context.Context, fs model.FlightSearch) (PriceResult, error) {
	departureDate := fs.DepartureDate.Format("2006-01-02")
	returnDate := ""
	if fs.ReturnDate != nil {
		returnDate = fs.ReturnDate.Format("2006-01-02")
	}
	return a.queryOffers(ctx, fs, departureDate, returnDate)
}

// ─── Internal helpers ─────────────────────────────────────────────────────────

// queryOffers calls the Flight Offers Search endpoint for a single date pair.
func (a *AmadeusProvider) queryOffers(
	ctx context.Context,
	fs model.FlightSearch,
	departureDate, returnDate string,
) (PriceResult, error) {
	q := url.Values{}
	q.Set("originLocationCode", fs.OriginAirport)
	q.Set("destinationLocationCode", fs.DestinationAirport)
	q.Set("departureDate", departureDate)
	q.Set("adults", "1")
	q.Set("currencyCode", "USD")
	q.Set("max", "5")
	if cls, ok := cabinClassMap[fs.CabinClass]; ok {
		q.Set("travelClass", cls)
	}
	if fs.DirectOnly {
		q.Set("nonStop", "true")
	}
	if len(fs.IncludeAirlines) > 0 {
		q.Set("includedAirlineCodes", strings.Join(fs.IncludeAirlines, ","))
	}
	if len(fs.ExcludeAirlines) > 0 {
		q.Set("excludedAirlineCodes", strings.Join(fs.ExcludeAirlines, ","))
	}
	if returnDate != "" {
		q.Set("returnDate", returnDate)
	}

	endpoint := a.baseURL + "/v2/shopping/flight-offers?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return PriceResult{}, err
	}
	// Use the freshly-fetched token (not the parameter, which is the struct field)
	tkn, err := a.getToken(ctx)
	if err != nil {
		return PriceResult{}, err
	}
	req.Header.Set("Authorization", "Bearer "+tkn)

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return PriceResult{}, fmt.Errorf("http: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return PriceResult{}, fmt.Errorf("amadeus HTTP %d: %s", resp.StatusCode, string(body))
	}

	var parsed amadeusFlightOffersResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return PriceResult{}, fmt.Errorf("parse response: %w", err)
	}
	if len(parsed.Errors) > 0 {
		return PriceResult{}, fmt.Errorf("amadeus error %d: %s", parsed.Errors[0].Code, parsed.Errors[0].Detail)
	}
	if len(parsed.Data) == 0 {
		return PriceResult{}, fmt.Errorf("no offers returned")
	}

	// Find the cheapest offer.
	bestCents := math.MaxInt64
	bestIdx := 0
	for i, offer := range parsed.Data {
		cents, err := parseCents(offer.Price.GrandTotal)
		if err != nil {
			continue
		}
		if cents < bestCents {
			bestCents = cents
			bestIdx = i
		}
	}

	best := parsed.Data[bestIdx]
	airline := ""
	if len(best.ValidatingAirlineCodes) > 0 {
		airline = best.ValidatingAirlineCodes[0]
	}
	deepLink := fmt.Sprintf("https://www.amadeus.com/en/search?origin=%s&destination=%s&departureDate=%s",
		fs.OriginAirport, fs.DestinationAirport, departureDate)

	return PriceResult{
		Currency:        best.Price.Currency,
		TotalPriceCents: bestCents,
		ObservedAt:      time.Now().UTC(),
		Provider:        a.Name(),
		DeepLink:        deepLink,
		RawPayload: map[string]any{
			"airline":       airline,
			"departureDate": departureDate,
			"returnDate":    returnDate,
			"grandTotal":    best.Price.GrandTotal,
		},
	}, nil
}

// parseCents converts a decimal price string (e.g. "523.40") to integer cents.
func parseCents(s string) (int, error) {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, err
	}
	return int(math.Round(f * 100)), nil
}

// ─── OAuth2 token ─────────────────────────────────────────────────────────────

// getToken returns a cached token, refreshing it if it has expired.
func (a *AmadeusProvider) getToken(ctx context.Context) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.token != "" && time.Now().Before(a.tokenExp) {
		return a.token, nil
	}

	data := url.Values{}
	data.Set("grant_type", "client_credentials")
	data.Set("client_id", a.clientID)
	data.Set("client_secret", a.clientSecret)

	req, err := http.NewRequestWithContext(ctx,
		http.MethodPost,
		a.baseURL+"/v1/security/oauth2/token",
		strings.NewReader(data.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("token request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token HTTP %d: %s", resp.StatusCode, string(body))
	}

	var tok amadeusTokenResponse
	if err := json.Unmarshal(body, &tok); err != nil {
		return "", fmt.Errorf("parse token: %w", err)
	}

	a.token = tok.AccessToken
	// Expire 60 s early to avoid using a token right as it expires.
	a.tokenExp = time.Now().Add(time.Duration(tok.ExpiresIn-60) * time.Second)
	log.Printf("amadeus: new token obtained, expires in %ds", tok.ExpiresIn)
	return a.token, nil
}

// ─── Amadeus API response types ───────────────────────────────────────────────

type amadeusTokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

type amadeusFlightOffersResponse struct {
	Data []struct {
		Price struct {
			GrandTotal string `json:"grandTotal"`
			Currency   string `json:"currency"`
		} `json:"price"`
		ValidatingAirlineCodes []string `json:"validatingAirlineCodes"`
	} `json:"data"`
	Errors []struct {
		Code   int    `json:"code"`
		Title  string `json:"title"`
		Detail string `json:"detail"`
	} `json:"errors"`
}
