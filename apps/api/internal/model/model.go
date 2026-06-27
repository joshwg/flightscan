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

// ─── PriceSnapshot & Notification ─────────────────────────────────────────────

type PriceSnapshot struct {
	ID              int64          `json:"id"`
	SearchID        int64          `json:"searchId"`
	Currency        string         `json:"currency"`
	TotalPriceCents int            `json:"totalPriceCents"`
	ObservedAt      time.Time      `json:"observedAt"`
	Provider        string         `json:"provider"`
	DeepLink        string         `json:"deepLink"`
	RawPayload      map[string]any `json:"rawPayload"`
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
