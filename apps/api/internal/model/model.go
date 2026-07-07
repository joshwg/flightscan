package model

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

var airportCodePattern = regexp.MustCompile(`^[A-Z]{3}$`)
var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,30}$`)

var allowedCabinClasses = []string{"economy", "plus", "business", "first"}
var allowedTripTypes = []string{"one_way", "round_trip"}

// Fare sub-tiers within a cabin class. Only some airlines expose branded
// sub-tiers (currently United via Duffel: Basic / Standard / Flexible);
// "any" accepts every fare and is the default.
var allowedFareSubtypes = []string{"any", "basic", "standard", "flexible"}

// ─── User ─────────────────────────────────────────────────────────────────────

type User struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	Phone        string    `json:"phone"`
	Timezone     string    `json:"timezone"`
	SMSEnabled   bool      `json:"smsEnabled"`
	EmailEnabled bool      `json:"emailEnabled"`
	IsAdmin      bool      `json:"isAdmin"`
	CreatedAt    time.Time `json:"createdAt"`

	// PasswordHash is intentionally excluded from JSON output.
	PasswordHash string `json:"-"`

	// TermsAgreedAt is nil until the user has accepted the Terms & Conditions.
	// Protected routes check this field; unagreed users are redirected to /agree-terms.
	TermsAgreedAt *time.Time `json:"termsAgreedAt,omitempty"`
}

func (u *User) Validate() error {
	if strings.TrimSpace(u.Name) == "" {
		return errors.New("name is required")
	}
	u.Username = strings.TrimSpace(u.Username)
	if u.Username != "" && !usernamePattern.MatchString(u.Username) {
		return errors.New("username must be 3–30 characters: letters, digits, _ . -")
	}
	u.Email = strings.ToLower(strings.TrimSpace(u.Email))
	if u.Email != "" && !strings.Contains(u.Email, "@") {
		return errors.New("email must be a valid email address")
	}
	if strings.TrimSpace(u.Timezone) == "" {
		u.Timezone = "America/Chicago"
	}
	return nil
}

// ─── Session ──────────────────────────────────────────────────────────────────

// IdleTimeout is the maximum time a session may go unused before expiry.
const IdleTimeout = 120 * time.Minute

type Session struct {
	Token        string
	UserID       int64
	CreatedAt    time.Time
	LastActiveAt time.Time
}

func (s *Session) IsExpired() bool {
	return time.Since(s.LastActiveAt) > IdleTimeout
}

// ─── FlightSearch ─────────────────────────────────────────────────────────────

type FlightSearch struct {
	ID                 int64      `json:"id"`
	UserID             int64      `json:"userId"`
	Title              string     `json:"title"`
	CabinClass         string     `json:"cabinClass"`
	// FareSubtype narrows the fare to a branded sub-tier within the cabin
	// class: "any" (default), "basic", "standard", or "flexible".
	// Providers apply it only to airlines that expose branded fares (United).
	FareSubtype        string     `json:"fareSubtype"`
	OriginAirport      string     `json:"originAirport"`
	DestinationAirport string     `json:"destinationAirport"`
	IncludeAirlines    []string   `json:"includeAirlines"`
	ExcludeAirlines    []string   `json:"excludeAirlines"`
	DirectOnly         bool       `json:"directOnly"`
	TripType           string     `json:"tripType"`
	DepartureDate      time.Time  `json:"departureDate"`
	DepartureFlexDays  int        `json:"departureFlexDays"`
	ReturnDate         *time.Time `json:"returnDate,omitempty"`
	ReturnFlexDays     int        `json:"returnFlexDays"`
	Active             bool       `json:"active"`
	CreatedAt          time.Time  `json:"createdAt"`
}

func (f *FlightSearch) Validate() error {
	if f.UserID == 0 {
		return errors.New("userId is required")
	}
	if strings.TrimSpace(f.Title) == "" {
		return errors.New("title is required")
	}
	if !slices.Contains(allowedCabinClasses, f.CabinClass) {
		return fmt.Errorf("cabinClass must be one of %v", allowedCabinClasses)
	}
	f.FareSubtype = strings.ToLower(strings.TrimSpace(f.FareSubtype))
	if f.FareSubtype == "" {
		f.FareSubtype = "any"
	}
	if !slices.Contains(allowedFareSubtypes, f.FareSubtype) {
		return fmt.Errorf("fareSubtype must be one of %v", allowedFareSubtypes)
	}
	f.OriginAirport = strings.ToUpper(f.OriginAirport)
	f.DestinationAirport = strings.ToUpper(f.DestinationAirport)
	if !airportCodePattern.MatchString(f.OriginAirport) {
		return errors.New("originAirport must be a valid three-letter airport code")
	}
	if !airportCodePattern.MatchString(f.DestinationAirport) {
		return errors.New("destinationAirport must be a valid three-letter airport code")
	}
	if !slices.Contains(allowedTripTypes, f.TripType) {
		return fmt.Errorf("tripType must be one of %v", allowedTripTypes)
	}
	if f.DepartureFlexDays < 0 || f.DepartureFlexDays > 3 {
		return errors.New("departureFlexDays must be between 0 and 3")
	}
	if f.ReturnFlexDays < 0 || f.ReturnFlexDays > 3 {
		return errors.New("returnFlexDays must be between 0 and 3")
	}
	if len(f.IncludeAirlines) > 10 {
		return errors.New("includeAirlines cannot exceed 10 entries")
	}
	if len(f.ExcludeAirlines) > 10 {
		return errors.New("excludeAirlines cannot exceed 10 entries")
	}
	if len(f.IncludeAirlines) > 0 && len(f.ExcludeAirlines) > 0 {
		for _, include := range f.IncludeAirlines {
			for _, exclude := range f.ExcludeAirlines {
				if strings.EqualFold(include, exclude) {
					return fmt.Errorf("airline %s cannot be both included and excluded", include)
				}
			}
		}
	}
	if f.TripType == "round_trip" {
		if f.ReturnDate == nil {
			return errors.New("returnDate is required for round_trip searches")
		}
		if !f.ReturnDate.After(f.DepartureDate) {
			return errors.New("returnDate must be after departureDate")
		}
	} else if f.ReturnDate != nil {
		return errors.New("returnDate is only valid for round_trip searches")
	}
	if !f.Active {
		f.Active = true
	}
	return nil
}

// ─── Event log ────────────────────────────────────────────────────────────────

// Event types recorded in the event_log table.
const (
	EventManualScan    = "manual_scan"    // admin clicked Scan Now
	EventNightlyScan   = "nightly_scan"   // scheduled daily sweep ran
	EventSearchCreated = "search_created" // a user added a flight search
)

// Event is one row in the audit event log.
type Event struct {
	ID         int64     `json:"id"`
	OccurredAt time.Time `json:"occurredAt"`
	EventType  string    `json:"eventType"`
	// UserID/Username identify who triggered the event; zero/empty for
	// system-initiated events like the nightly scan.
	UserID   int64  `json:"userId,omitempty"`
	Username string `json:"username,omitempty"`
	// SearchID links the event to a flight search when applicable.
	SearchID int64  `json:"searchId,omitempty"`
	Detail   string `json:"detail"`
}

// ─── PriceSnapshot & Notification ─────────────────────────────────────────────

// ─── Admin status ────────────────────────────────────────────────────────────

// SweepRecord is one row from the sweeps table.
type SweepRecord struct {
	ID            int64     `json:"id"`
	RanAt         time.Time `json:"ranAt"`
	TotalSearches int       `json:"totalSearches"`
	UniqueRoutes  int       `json:"uniqueRoutes"`
	Improved      int       `json:"improved"`
	Errors        int       `json:"errors"`
}

// AdminStatus is returned by GET /api/admin/status.
type AdminStatus struct {
	Provider      string       `json:"provider"`
	DailyScanHour int          `json:"dailyScanHour"`
	NextSweepAt   time.Time    `json:"nextSweepAt"`
	LastSweep     *SweepRecord `json:"lastSweep"` // nil if no sweep has run yet
}

// ─── PriceStats ───────────────────────────────────────────────────────────────

// DailyPrice is the last recorded price on a single UTC calendar day.
type DailyPrice struct {
	Date       string `json:"date"`       // "2026-06-01"
	PriceCents int    `json:"priceCents"`
	Currency   string `json:"currency"`
}

// PriceStats is returned by GET /api/searches/{id}/price-stats.
type PriceStats struct {
	HasData           bool      `json:"hasData"`
	Currency          string    `json:"currency"`
	LastUpdated       time.Time `json:"lastUpdated"`
	LowestPriceCents  int       `json:"lowestPriceCents"`
	HighestPriceCents int       `json:"highestPriceCents"`

	// Exact dates — price for the originally requested departure/return dates.
	ExactPriceCents  int    `json:"exactPriceCents"`
	ExactDepartDate  string `json:"exactDepartDate"` // yyyy-MM-dd
	ExactReturnDate  string `json:"exactReturnDate"` // yyyy-MM-dd or "" for one-way
	// ExactAirline/ExactAirlineName are populated when the provider reports which
	// airline the fare is for (currently Duffel only); empty when unknown.
	ExactAirline     string `json:"exactAirline"`
	ExactAirlineName string `json:"exactAirlineName"`

	// Best in window — the cheapest (departure, return) combination found.
	// Equal to the exact dates when no cheaper combination exists.
	BestPriceCents    int    `json:"bestPriceCents"`
	BestDepartDate    string `json:"bestDepartDate"`
	BestReturnDate    string `json:"bestReturnDate"`
	BestIsSameAsExact bool   `json:"bestIsSameAsExact"`
	BestAirline       string `json:"bestAirline"`
	BestAirlineName   string `json:"bestAirlineName"`

	// 30-day time series — one data point per UTC calendar day.
	// ExactSeries tracks the price for the exact requested dates over time.
	// BestSeries tracks the cheapest combination available each day.
	// When flex days = 0, both series are identical.
	ExactSeries []DailyPrice `json:"exactSeries"`
	BestSeries  []DailyPrice `json:"bestSeries"`
}

// WindowPrice is the price for one specific (departure, return) date pair
// within a flex-date window.  ReturnDate is empty for one-way searches.
type WindowPrice struct {
	FlightDate       string `json:"flightDate"`        // departure yyyy-MM-dd
	ReturnDate       string `json:"returnDate"`         // return yyyy-MM-dd; empty for one-way
	PriceCents       int    `json:"priceCents"`
	Currency         string `json:"currency"`
	IsExactDates     bool   `json:"isExactDates"`      // true = matches the originally requested dates
	IsLowestInWindow bool   `json:"isLowestInWindow"`  // true = cheapest combination in the window
}

// ─── PriceSnapshot ────────────────────────────────────────────────────────────

type PriceSnapshot struct {
	ID              int64          `json:"id"`
	SearchID        int64          `json:"searchId"`
	Currency        string         `json:"currency"`
	TotalPriceCents int            `json:"totalPriceCents"`
	ObservedAt      time.Time      `json:"observedAt"`
	Provider        string         `json:"provider"`
	DeepLink        string         `json:"deepLink"`
	// FlightDate is the specific departure date (yyyy-MM-dd).
	FlightDate string `json:"flightDate,omitempty"`
	// ReturnDate is the specific return date (yyyy-MM-dd); empty/NULL for one-way.
	ReturnDate *string `json:"returnDate,omitempty"`
	// SnapshotType is 'exact' (requested dates) or 'best' (cheapest in window).
	// Empty for legacy snapshots recorded before flex-date support.
	SnapshotType string `json:"snapshotType,omitempty"`
	RawPayload   map[string]any `json:"rawPayload"`
}

type Notification struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"userId"`
	SearchID  int64     `json:"searchId"`
	Channel   string    `json:"channel"`
	EventType string    `json:"eventType"`
	Message   string    `json:"message"`
	SentAt    time.Time `json:"sentAt"`
}
