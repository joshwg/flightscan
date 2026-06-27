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
		AdminPassword:    os.Getenv("FLIGHTSCAN_ADMIN_PWD"),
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
