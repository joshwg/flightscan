package httpapi

import (
	"log"
	"net/http"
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
	go func() {
		result, err := r.service.RunDailySweep(req.Context())
		if err != nil {
			log.Printf("admin scan error: %v", err)
			return
		}
		r.service.RecordSweep(req.Context(), result)
	}()
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "scan started"})
}
