package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"flightscan/apps/api/internal/db"
	"flightscan/apps/api/internal/model"
)

const sessionCookieName = "fs_session"

type contextKey string

const ctxKeyUser contextKey = "user"

func withUser(ctx context.Context, u model.User) context.Context {
	return context.WithValue(ctx, ctxKeyUser, u)
}

func userFromContext(ctx context.Context) (model.User, bool) {
	u, ok := ctx.Value(ctxKeyUser).(model.User)
	return u, ok
}

// requireAuth validates the session cookie, refreshes its idle timer, and
// injects the authenticated user into the request context.
func (r *Router) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		cookie, err := req.Cookie(sessionCookieName)
		if err != nil {
			writeError(w, http.StatusUnauthorized, errors.New("not authenticated"))
			return
		}

		session, err := r.repo.GetSession(req.Context(), cookie.Value)
		if errors.Is(err, db.ErrNotFound) || session.IsExpired() {
			// Clear stale cookie
			http.SetCookie(w, &http.Cookie{
				Name: sessionCookieName, Value: "", MaxAge: -1, Path: "/",
			})
			writeError(w, http.StatusUnauthorized, errors.New("session expired — please log in again"))
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}

		// Refresh idle timer
		now := time.Now().UTC()
		_ = r.repo.TouchSession(req.Context(), cookie.Value, now)

		user, err := r.repo.GetUser(req.Context(), session.UserID)
		if err != nil {
			writeError(w, http.StatusUnauthorized, errors.New("user not found"))
			return
		}

		next.ServeHTTP(w, req.WithContext(withUser(req.Context(), user)))
	})
}

// requireAdmin chains requireAuth then checks the is_admin flag.
func (r *Router) requireAdmin(next http.Handler) http.Handler {
	return r.requireAuth(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		u, _ := userFromContext(req.Context())
		if !u.IsAdmin {
			writeError(w, http.StatusForbidden, errors.New("admin access required"))
			return
		}
		next.ServeHTTP(w, req)
	}))
}

// auth/admin convenience wrappers for HandlerFunc values.
func (r *Router) auth(h http.HandlerFunc) http.Handler  { return r.requireAuth(h) }
func (r *Router) admin(h http.HandlerFunc) http.Handler { return r.requireAdmin(h) }
