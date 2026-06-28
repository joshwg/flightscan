package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"flightscan/apps/api/internal/auth"
	"flightscan/apps/api/internal/db"
	"flightscan/apps/api/internal/model"
)

// POST /api/auth/login   body: {"username":"…","password":"…"}
func (r *Router) handleLogin(w http.ResponseWriter, req *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if body.Username == "" || body.Password == "" {
		writeError(w, http.StatusBadRequest, errors.New("username and password are required"))
		return
	}

	user, err := r.repo.GetUserByUsername(req.Context(), body.Username)
	if errors.Is(err, db.ErrNotFound) || !auth.CheckPassword(body.Password, user.PasswordHash) {
		writeError(w, http.StatusUnauthorized, errors.New("invalid username or password"))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	token, err := auth.GenerateSessionToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	now := time.Now().UTC()
	if err := r.repo.CreateSession(req.Context(), model.Session{
		Token:        token,
		UserID:       user.ID,
		CreatedAt:    now,
		LastActiveAt: now,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		// MaxAge mirrors the idle timeout so the browser clears stale cookies
		MaxAge: int(model.IdleTimeout.Seconds()),
	})

	user.PasswordHash = "" // never send hash
	writeJSON(w, http.StatusOK, user)
}

// POST /api/auth/logout
func (r *Router) handleLogout(w http.ResponseWriter, req *http.Request) {
	cookie, err := req.Cookie(sessionCookieName)
	if err == nil {
		_ = r.repo.DeleteSession(req.Context(), cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: "", MaxAge: -1, Path: "/",
	})
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/auth/me  — returns the currently authenticated user (no password hash).
func (r *Router) handleMe(w http.ResponseWriter, req *http.Request) {
	u, _ := userFromContext(req.Context())
	u.PasswordHash = ""
	writeJSON(w, http.StatusOK, u)
}

// POST /api/auth/agree-terms  — records the authenticated user's acceptance of T&C.
// Admins are exempt but can still call this endpoint without error.
func (r *Router) handleAgreeTerms(w http.ResponseWriter, req *http.Request) {
	caller, _ := userFromContext(req.Context())
	if err := r.repo.AgreeTerms(req.Context(), caller.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	user, err := r.repo.GetUser(req.Context(), caller.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	user.PasswordHash = ""
	writeJSON(w, http.StatusOK, user)
}

// PUT /api/users/{id}/password  — admin sets any user's password.
// body: {"password":"…"}
func (r *Router) handleSetPassword(w http.ResponseWriter, req *http.Request) {
	targetID, err := pathID(req, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if len(body.Password) < 8 {
		writeError(w, http.StatusBadRequest, errors.New("password must be at least 8 characters"))
		return
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if err := r.repo.SetUserPassword(req.Context(), targetID, hash); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, db.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
