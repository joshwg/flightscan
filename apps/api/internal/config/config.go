package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	HTTPAddress      string
	DatabasePath     string
	DailySearchHour  int
	EmailFromAddress string
	ClickSendSender  string
	AdminPassword    string // Required when no admin user exists in the DB

	// Email notifications via Resend (https://resend.com)
	ResendAPIKey      string
	ResendFromAddress string // e.g. "FlightScan <alerts@yourdomain.com>" or "onboarding@resend.dev"

	// Flight pricing provider — "mock" (default), "duffel", or "rapidapi"
	FlightProvider string

	// Duffel — https://duffel.com/docs/api
	DuffelAPIKey string
	DuffelBaseURL string // defaults to https://api.duffel.com

	// RapidAPI — https://rapidapi.com (any flight search API)
	RapidAPIKey      string
	RapidAPIHost     string // e.g. "sky-scrapper.p.rapidapi.com"
	RapidAPIBaseURL  string // full base URL e.g. "https://sky-scrapper.p.rapidapi.com"
}

func Load() (Config, error) {
	hour, err := envInt("DAILY_SEARCH_HOUR", 8)
	if err != nil {
		return Config{}, err
	}
	if hour < 0 || hour > 23 {
		return Config{}, fmt.Errorf("DAILY_SEARCH_HOUR must be between 0 and 23")
	}

	return Config{
		HTTPAddress:      envOrDefault("HTTP_ADDRESS", ":5050"),
		DatabasePath:     envOrDefault("DATABASE_PATH", "flightscan.db"),
		DailySearchHour:  hour,
		EmailFromAddress: envOrDefault("EMAIL_FROM_ADDRESS", "alerts@example.com"),
		ClickSendSender:  envOrDefault("CLICKSEND_SENDER", "FlightScan"),
		AdminPassword:     os.Getenv("FLIGHTSCAN_ADMIN_PWD"),
		ResendAPIKey:      os.Getenv("RESEND_API_KEY"),
		ResendFromAddress: envOrDefault("RESEND_FROM_ADDRESS", "FlightScan <no-reply@flightscan.new-leaf.com>"),
		FlightProvider:   envOrDefault("FLIGHT_PROVIDER", "mock"),
		DuffelAPIKey:     os.Getenv("DUFFEL_API_KEY"),
		DuffelBaseURL:    envOrDefault("DUFFEL_BASE_URL", "https://api.duffel.com"),
		RapidAPIKey:      os.Getenv("RAPIDAPI_KEY"),
		RapidAPIHost:     os.Getenv("RAPIDAPI_HOST"),
		RapidAPIBaseURL:  os.Getenv("RAPIDAPI_BASE_URL"),
	}, nil
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) (int, error) {
	if v := os.Getenv(key); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return 0, fmt.Errorf("parse %s: %w", key, err)
		}
		return n, nil
	}
	return fallback, nil
}
