package search

import (
	"context"
	"fmt"
	"log"
	"time"

	"flightscan/apps/api/internal/model"
)

type Scheduler struct {
	service *Service
	hour    int
}

func NewScheduler(service *Service, hour int) *Scheduler {
	return &Scheduler{service: service, hour: hour}
}

func (s *Scheduler) Start(ctx context.Context) {
	for {
		delay := UntilNextRun(time.Now().UTC(), s.hour)
		log.Printf("scheduler: next sweep in %v (at %02d:00 UTC)", delay.Round(time.Minute), s.hour)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			result, err := s.service.RunDailySweep(ctx)
			if err != nil {
				log.Printf("scheduler: sweep error: %v", err)
				s.service.LogEvent(ctx, model.Event{
					EventType: model.EventNightlyScan,
					Detail:    fmt.Sprintf("nightly scan failed: %v", err),
				})
			} else {
				log.Printf("scheduler: sweep complete — %d searches, %d unique routes, %d improved, %d errors",
					result.TotalSearches, result.UniqueRoutes, result.Improved, result.Errors)
				s.service.RecordSweep(ctx, result)
				s.service.LogEvent(ctx, model.Event{
					EventType: model.EventNightlyScan,
					Detail: fmt.Sprintf("nightly scan complete: %d searches, %d unique routes, %d improved, %d errors",
						result.TotalSearches, result.UniqueRoutes, result.Improved, result.Errors),
				})
			}
		}
	}
}

// UntilNextRun returns the duration from now until the next occurrence of
// hour:00:00 UTC. Exported so it can be tested from outside this package.
func UntilNextRun(now time.Time, hour int) time.Duration {
	next := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, time.UTC)
	if !next.After(now) {
		next = next.Add(24 * time.Hour)
	}
	return next.Sub(now)
}
