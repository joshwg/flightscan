package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"flightscan/apps/api/internal/auth"
	"flightscan/apps/api/internal/config"
	"flightscan/apps/api/internal/db"
	"flightscan/apps/api/internal/model"
	"flightscan/apps/api/internal/notify"
	"flightscan/apps/api/internal/search"
)

type Router struct {
	repo     *db.Repository
	service  *search.Service
	notifier *notify.Multiplexer
	cfg      config.Config
	mux      *http.ServeMux
}

func NewRouter(repo *db.Repository, service *search.Service, notifier *notify.Multiplexer, cfg config.Config) http.Handler {
	r := &Router{
		repo:     repo,
		service:  service,
		notifier: notifier,
		cfg:      cfg,
		mux:      http.NewServeMux(),
	}
	r.routes()
	return withJSONLogging(r.mux)
}

// sendWelcomeEmailAsync fires the welcome-email notification (new account creation)
// in the background so the request isn't held up by an outbound email call.
func (r *Router) sendWelcomeEmailAsync(user model.User) {
	if user.Email == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		for _, err := range r.notifier.NotifyWelcome(ctx, user) {
			log.Printf("welcome email: %v", err)
		}
	}()
}

// sendEmailChangedAsync notifies the new address that it's now linked to the account
// and alerts the old address in case the change wasn't made by the account owner.
func (r *Router) sendEmailChangedAsync(user model.User, oldEmail string) {
	if user.Email == "" && oldEmail == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		for _, err := range r.notifier.NotifyEmailChanged(ctx, user, oldEmail) {
			log.Printf("email-changed notice: %v", err)
		}
	}()
}

func (r *Router) routes() {
	// ── Public ──────────────────────────────────────────────────────────────
	r.mux.HandleFunc("GET /health", r.handleHealth)
	r.mux.HandleFunc("POST /api/auth/login", r.handleLogin)
	r.mux.HandleFunc("POST /api/auth/logout", r.handleLogout)

	// ── Authenticated ────────────────────────────────────────────────────────
	r.mux.Handle("GET /api/auth/me",           r.auth(r.handleMe))
	r.mux.Handle("POST /api/auth/agree-terms", r.auth(r.handleAgreeTerms))

	// Users — listing all users is admin-only; non-admins use /api/auth/me
	r.mux.Handle("GET /api/users",                   r.admin(r.handleListUsers))
	// Check availability without exposing the full user list (auth required, non-admin safe)
	r.mux.Handle("GET /api/users/check-username", r.auth(r.handleCheckUsername))
	r.mux.Handle("GET /api/users/check-email",    r.auth(r.handleCheckEmail))
	r.mux.Handle("POST /api/users",             r.admin(r.handleCreateUser))
	r.mux.Handle("GET /api/users/{id}",         r.auth(r.handleGetUser))
	r.mux.Handle("PUT /api/users/{id}",         r.auth(r.handleUpdateUser)) // self-edit allowed; admin can edit anyone
	r.mux.Handle("DELETE /api/users/{id}",      r.admin(r.handleDeleteUser))
	r.mux.Handle("PUT /api/users/{id}/password", r.admin(r.handleSetPassword))
	r.mux.Handle("GET /api/users/{id}/searches",  r.auth(r.handleListUserSearches))
	r.mux.Handle("POST /api/users/{id}/searches", r.auth(r.handleCreateSearch))

	// Searches — any authenticated user
	r.mux.Handle("GET /api/searches/{id}",           r.auth(r.handleGetSearch))
	r.mux.Handle("PUT /api/searches/{id}",           r.auth(r.handleUpdateSearch))
	r.mux.Handle("DELETE /api/searches/{id}",        r.auth(r.handleDeleteSearch))
	r.mux.Handle("POST /api/searches/{id}/run",      r.auth(r.handleRunSearch))
	r.mux.Handle("GET /api/searches/{id}/snapshots",   r.auth(r.handleListSnapshots))
	r.mux.Handle("GET /api/searches/{id}/price-stats", r.auth(r.handleGetPriceStats))

	// Admin
	r.mux.Handle("GET /api/admin/status",  r.admin(r.handleAdminStatus))
	r.mux.Handle("POST /api/admin/scan",   r.admin(r.handleAdminScan))
	r.mux.Handle("GET /api/admin/events",  r.admin(r.handleAdminEvents))
}

// ─── Health ───────────────────────────────────────────────────────────────────

func (r *Router) handleHealth(w http.ResponseWriter, req *http.Request) {
	// Single lightweight query to confirm the DB is reachable.
	stats, err := r.repo.HealthStats(req.Context())

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "FlightScan API\n")
	fmt.Fprintf(w, "==============\n")
	if err != nil {
		fmt.Fprintf(w, "status:   degraded\n")
		fmt.Fprintf(w, "database: error — %s\n", err.Error())
	} else {
		fmt.Fprintf(w, "status:   ok\n")
		fmt.Fprintf(w, "database: ok\n")
		fmt.Fprintf(w, "users:    %d (%d admin)\n", stats.Users, stats.Admins)
		fmt.Fprintf(w, "searches: %d tracked\n", stats.Searches)
	}
	fmt.Fprintf(w, "host:     %s\n", req.Host)
}

// ─── Users ────────────────────────────────────────────────────────────────────

// GET /api/users/check-username?username=foo[&excludeId=2]
// Returns {"available":true} or {"available":false}.
// excludeId (optional) exempts that user's own username from the clash check (for edits).
func (r *Router) handleCheckUsername(w http.ResponseWriter, req *http.Request) {
	username := req.URL.Query().Get("username")
	excludeID, _ := strconv.ParseInt(req.URL.Query().Get("excludeId"), 10, 64)
	if username == "" {
		writeJSON(w, http.StatusOK, map[string]bool{"available": false})
		return
	}
	ok, err := r.repo.UsernameAvailable(req.Context(), username, excludeID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"available": ok})
}

// GET /api/users/check-email?email=foo@bar.com[&excludeId=2]
func (r *Router) handleCheckEmail(w http.ResponseWriter, req *http.Request) {
	email := req.URL.Query().Get("email")
	excludeID, _ := strconv.ParseInt(req.URL.Query().Get("excludeId"), 10, 64)
	if email == "" {
		writeJSON(w, http.StatusOK, map[string]bool{"available": true})
		return
	}
	ok, err := r.repo.EmailAvailable(req.Context(), email, excludeID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"available": ok})
}

func (r *Router) handleListUsers(w http.ResponseWriter, req *http.Request) {
	users, err := r.repo.ListUsers(req.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (r *Router) handleCreateUser(w http.ResponseWriter, req *http.Request) {
	var input struct {
		model.User
		Password string `json:"password"`
	}
	if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := input.User.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if input.Password != "" {
		if len(input.Password) < 8 {
			writeError(w, http.StatusBadRequest, errors.New("password must be at least 8 characters"))
			return
		}
		hash, err := auth.HashPassword(input.Password)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		input.User.PasswordHash = hash
	}
	// Normal admins cannot promote a new user to admin via this endpoint
	// (they CAN — admin creating admin is permitted; non-admin is already blocked by requireAdmin)
	user, err := r.repo.CreateUser(req.Context(), input.User)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	r.sendWelcomeEmailAsync(user)
	writeJSON(w, http.StatusCreated, user)
}

func (r *Router) handleGetUser(w http.ResponseWriter, req *http.Request) {
	id, err := pathID(req, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	user, err := r.repo.GetUser(req.Context(), id)
	if err != nil {
		writeNotFoundOrInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (r *Router) handleUpdateUser(w http.ResponseWriter, req *http.Request) {
	targetID, err := pathID(req, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	caller, _ := userFromContext(req.Context())
	isSelf := caller.ID == targetID

	// Non-admins may only edit themselves.
	if !caller.IsAdmin && !isSelf {
		writeError(w, http.StatusForbidden, errors.New("you may only edit your own profile"))
		return
	}

	existing, err := r.repo.GetUser(req.Context(), targetID)
	if err != nil {
		writeNotFoundOrInternal(w, err)
		return
	}

	var input model.User
	if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	// Non-admins editing themselves: preserve their existing username and isAdmin.
	if !caller.IsAdmin {
		input.Username = existing.Username // username is immutable by non-admins
		input.IsAdmin = existing.IsAdmin   // non-admins cannot promote themselves
	}

	// Admins cannot remove their own admin flag.
	if isSelf && caller.IsAdmin && !input.IsAdmin {
		writeError(w, http.StatusBadRequest, errors.New("admin cannot remove their own admin flag"))
		return
	}

	if err := input.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	user, err := r.repo.UpdateUser(req.Context(), targetID, input)
	if err != nil {
		writeNotFoundOrInternal(w, err)
		return
	}
	if !strings.EqualFold(user.Email, existing.Email) {
		r.sendEmailChangedAsync(user, existing.Email)
	}
	writeJSON(w, http.StatusOK, user)
}

func (r *Router) handleDeleteUser(w http.ResponseWriter, req *http.Request) {
	id, err := pathID(req, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	caller, _ := userFromContext(req.Context())
	if caller.ID == id {
		writeError(w, http.StatusBadRequest, errors.New("admin cannot delete their own account"))
		return
	}
	if err := r.repo.DeleteUser(req.Context(), id); err != nil {
		writeNotFoundOrInternal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (r *Router) handleListUserSearches(w http.ResponseWriter, req *http.Request) {
	userID, err := pathID(req, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	searches, err := r.repo.ListSearchesByUser(req.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, searches)
}

func (r *Router) handleCreateSearch(w http.ResponseWriter, req *http.Request) {
	userID, err := pathID(req, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var input model.FlightSearch
	if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	input.UserID = userID
	if err := input.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s, err := r.repo.CreateSearch(req.Context(), input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	caller, _ := userFromContext(req.Context())
	r.repo.LogEvent(req.Context(), model.Event{
		EventType: model.EventSearchCreated,
		UserID:    caller.ID,
		Username:  caller.Username,
		SearchID:  s.ID,
		Detail: fmt.Sprintf("added flight %s→%s (%s) %q for user %d",
			s.OriginAirport, s.DestinationAirport, s.TripType, s.Title, s.UserID),
	})
	writeJSON(w, http.StatusCreated, s)
}

// ─── Searches ─────────────────────────────────────────────────────────────────

func (r *Router) handleGetSearch(w http.ResponseWriter, req *http.Request) {
	id, err := pathID(req, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s, err := r.repo.GetSearch(req.Context(), id)
	if err != nil {
		writeNotFoundOrInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (r *Router) handleUpdateSearch(w http.ResponseWriter, req *http.Request) {
	id, err := pathID(req, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	existing, err := r.repo.GetSearch(req.Context(), id)
	if err != nil {
		writeNotFoundOrInternal(w, err)
		return
	}
	var input model.FlightSearch
	if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	input.UserID = existing.UserID
	if err := input.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	updated, err := r.repo.UpdateSearch(req.Context(), id, input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (r *Router) handleDeleteSearch(w http.ResponseWriter, req *http.Request) {
	id, err := pathID(req, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := r.repo.DeleteSearch(req.Context(), id); err != nil {
		writeNotFoundOrInternal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (r *Router) handleRunSearch(w http.ResponseWriter, req *http.Request) {
	id, err := pathID(req, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, err := r.service.RunSearch(req.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (r *Router) handleListSnapshots(w http.ResponseWriter, req *http.Request) {
	id, err := pathID(req, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	snaps, err := r.repo.ListSnapshots(req.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, snaps)
}

func (r *Router) handleGetPriceStats(w http.ResponseWriter, req *http.Request) {
	id, err := pathID(req, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	stats, err := r.repo.GetPriceStats(req.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func pathID(req *http.Request, key string) (int64, error) {
	raw := req.PathValue(key)
	if idx := strings.Index(raw, "/"); idx != -1 {
		raw = raw[:idx]
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid id in path")
	}
	return id, nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("encode json response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func writeNotFoundOrInternal(w http.ResponseWriter, err error) {
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, err)
	} else {
		writeError(w, http.StatusInternalServerError, err)
	}
}

func withJSONLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		log.Printf("%s %s", req.Method, req.URL.Path)
		next.ServeHTTP(w, req)
	})
}

