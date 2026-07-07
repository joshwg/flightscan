package httpapi

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"time"

	"flightscan/apps/api/internal/model"
	"flightscan/apps/api/internal/search"
)

// GET /api/admin/status — provider name, last sweep, next sweep time.
func (r *Router) handleAdminStatus(w http.ResponseWriter, req *http.Request) {
	last, err := r.repo.LastSweep(req.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	next := search.UntilNextRun(time.Now().UTC(), r.cfg.DailySearchHour)

	writeJSON(w, http.StatusOK, model.AdminStatus{
		Provider:      r.service.ProviderName(),
		DailyScanHour: r.cfg.DailySearchHour,
		NextSweepAt:   time.Now().UTC().Add(next),
		LastSweep:     last,
	})
}

// POST /api/admin/scan — trigger a manual sweep immediately.
func (r *Router) handleAdminScan(w http.ResponseWriter, req *http.Request) {
	caller, _ := userFromContext(req.Context())
	r.repo.LogEvent(req.Context(), model.Event{
		EventType: model.EventManualScan,
		UserID:    caller.ID,
		Username:  caller.Username,
		Detail:    "admin triggered a manual scan",
	})

	go func() {
		// Detached context: req.Context() is canceled as soon as the 202
		// response is written, which would abort the sweep mid-flight.
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		result, err := r.service.RunDailySweep(ctx)
		if err != nil {
			log.Printf("admin scan error: %v", err)
			return
		}
		r.service.RecordSweep(ctx, result)
	}()
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "scan started"})
}

// GET /api/admin/events — recent audit events, newest first.
func (r *Router) handleAdminEvents(w http.ResponseWriter, req *http.Request) {
	limit, _ := strconv.Atoi(req.URL.Query().Get("limit"))
	events, err := r.repo.ListEvents(req.Context(), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, events)
}
