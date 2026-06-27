package tests

import (
	"testing"
	"time"

	"flightscan/apps/api/internal/search"
)

func TestUntilNextRunSameDay(t *testing.T) {
	now := time.Date(2026, 6, 26, 7, 30, 0, 0, time.UTC)
	delay := search.UntilNextRun(now, 8)
	if delay != 30*time.Minute {
		t.Fatalf("expected 30m delay, got %v", delay)
	}
}

func TestUntilNextRunNextDay(t *testing.T) {
	now := time.Date(2026, 6, 26, 10, 0, 0, 0, time.UTC)
	delay := search.UntilNextRun(now, 8)
	if delay != 22*time.Hour {
		t.Fatalf("expected 22h delay, got %v", delay)
	}
}
