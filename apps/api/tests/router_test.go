package tests

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"flightscan/apps/api/internal/auth"
	"flightscan/apps/api/internal/config"
	"flightscan/apps/api/internal/db"
	"flightscan/apps/api/internal/httpapi"
	"flightscan/apps/api/internal/model"
	"flightscan/apps/api/internal/notify"
	"flightscan/apps/api/internal/search"

	_ "modernc.org/sqlite"
)

// ── Test harness ──────────────────────────────────────────────────────────────

type harness struct {
	handler    http.Handler
	repo       *db.Repository
	adminID    int64
	adminCookie *http.Cookie
}

func newHarness(t *testing.T) *harness {
	t.Helper()

	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { database.Close() })

	if err := db.Migrate(context.Background(), database); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	repo := db.NewRepository(database)
	notifier := notify.NewMultiplexer()
	svc := search.NewService(repo, notifier, search.NewMockProvider())
	handler := httpapi.NewRouter(repo, svc, notifier, config.Config{DailySearchHour: 8})

	// Seed one admin user so we can test authenticated routes.
	hash, err := auth.HashPassword("adminpass")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	admin, err := repo.CreateUser(context.Background(), model.User{
		Username:     "admin",
		Name:         "Test Admin",
		Timezone:     "America/Chicago",
		IsAdmin:      true,
		PasswordHash: hash,
	})
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}

	h := &harness{handler: handler, repo: repo, adminID: admin.ID}
	h.adminCookie = h.login(t, "admin", "adminpass")
	return h
}

// login POSTs to /api/auth/login and returns the session cookie.
func (h *harness) login(t *testing.T, username, password string) *http.Cookie {
	t.Helper()
	w := h.do(t, http.MethodPost, "/api/auth/login", nil,
		fmt.Sprintf(`{"username":%q,"password":%q}`, username, password))
	for _, c := range w.Result().Cookies() {
		if c.Name == "fs_session" {
			return c
		}
	}
	return nil
}

// do makes a request against the handler. Pass cookie=nil for unauthenticated.
// body may be nil or a JSON string.
func (h *harness) do(t *testing.T, method, path string, cookie *http.Cookie, body string) *httptest.ResponseRecorder {
	t.Helper()
	var bodyReader io.Reader
	if body != "" {
		bodyReader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, bodyReader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	h.handler.ServeHTTP(w, req)
	return w
}

// as is a shorthand for authenticated requests.
func (h *harness) as(t *testing.T, cookie *http.Cookie, method, path, body string) *httptest.ResponseRecorder {
	return h.do(t, method, path, cookie, body)
}

// assertStatus fails the test if the response code doesn't match.
func assertStatus(t *testing.T, w *httptest.ResponseRecorder, want int) {
	t.Helper()
	if w.Code != want {
		t.Errorf("status: got %d, want %d  (body: %s)", w.Code, want, w.Body.String())
	}
}

// bodyJSON decodes the response body into v.
func bodyJSON(t *testing.T, w *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
		t.Fatalf("decode body: %v — raw: %s", err, w.Body.String())
	}
}

// ── Health ────────────────────────────────────────────────────────────────────

func TestHealth(t *testing.T) {
	h := newHarness(t)
	w := h.do(t, http.MethodGet, "/health", nil, "")
	assertStatus(t, w, http.StatusOK)
	body := w.Body.String()
	if !strings.Contains(body, "status:   ok") {
		t.Errorf("health body missing 'status: ok': %s", body)
	}
	if !strings.Contains(body, "database: ok") {
		t.Errorf("health body missing 'database: ok': %s", body)
	}
	ct := w.Header().Get("Content-Type")
	if !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("Content-Type: got %q, want text/plain", ct)
	}
}

// ── Auth — login ──────────────────────────────────────────────────────────────

func TestLoginValid(t *testing.T) {
	h := newHarness(t)
	w := h.do(t, http.MethodPost, "/api/auth/login", nil,
		`{"username":"admin","password":"adminpass"}`)
	assertStatus(t, w, http.StatusOK)

	var user map[string]any
	bodyJSON(t, w, &user)
	if user["username"] != "admin" {
		t.Errorf("username: got %v, want admin", user["username"])
	}
	if _, ok := user["passwordHash"]; ok {
		t.Error("passwordHash must not appear in response")
	}

	// Cookie must be set
	found := false
	for _, c := range w.Result().Cookies() {
		if c.Name == "fs_session" {
			found = true
			if !c.HttpOnly {
				t.Error("session cookie must be HttpOnly")
			}
		}
	}
	if !found {
		t.Error("fs_session cookie not set on successful login")
	}
}

func TestLoginWrongPassword(t *testing.T) {
	h := newHarness(t)
	w := h.do(t, http.MethodPost, "/api/auth/login", nil,
		`{"username":"admin","password":"wrong"}`)
	assertStatus(t, w, http.StatusUnauthorized)
}

func TestLoginUnknownUser(t *testing.T) {
	h := newHarness(t)
	w := h.do(t, http.MethodPost, "/api/auth/login", nil,
		`{"username":"ghost","password":"anything"}`)
	assertStatus(t, w, http.StatusUnauthorized)
}

func TestLoginMissingFields(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		name string
		body string
	}{
		{"empty body", ""},
		{"missing password", `{"username":"admin"}`},
		{"missing username", `{"password":"adminpass"}`},
		{"empty strings", `{"username":"","password":""}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := h.do(t, http.MethodPost, "/api/auth/login", nil, tc.body)
			if w.Code == http.StatusOK {
				t.Errorf("%s: expected non-200, got 200", tc.name)
			}
		})
	}
}

// ── Auth — logout ─────────────────────────────────────────────────────────────

func TestLogout(t *testing.T) {
	h := newHarness(t)
	w := h.as(t, h.adminCookie, http.MethodPost, "/api/auth/logout", "")
	assertStatus(t, w, http.StatusNoContent)

	// Cookie should be cleared (MaxAge=-1)
	for _, c := range w.Result().Cookies() {
		if c.Name == "fs_session" && c.MaxAge >= 0 {
			t.Error("session cookie not cleared on logout")
		}
	}
}

func TestLogoutUnauthenticated(t *testing.T) {
	h := newHarness(t)
	// Logout is public; unauthenticated calls should succeed (no-op)
	w := h.do(t, http.MethodPost, "/api/auth/logout", nil, "")
	assertStatus(t, w, http.StatusNoContent)
}

// ── Auth — /me ────────────────────────────────────────────────────────────────

func TestMeAuthenticated(t *testing.T) {
	h := newHarness(t)
	w := h.as(t, h.adminCookie, http.MethodGet, "/api/auth/me", "")
	assertStatus(t, w, http.StatusOK)
	var user map[string]any
	bodyJSON(t, w, &user)
	if user["username"] != "admin" {
		t.Errorf("username: got %v", user["username"])
	}
}

func TestMeUnauthenticated(t *testing.T) {
	h := newHarness(t)
	w := h.do(t, http.MethodGet, "/api/auth/me", nil, "")
	assertStatus(t, w, http.StatusUnauthorized)
}

func TestMeAfterLogout(t *testing.T) {
	h := newHarness(t)
	h.do(t, http.MethodPost, "/api/auth/logout", h.adminCookie, "") // logout
	w := h.as(t, h.adminCookie, http.MethodGet, "/api/auth/me", "") // stale cookie
	assertStatus(t, w, http.StatusUnauthorized)
}

// ── Users — list ──────────────────────────────────────────────────────────────

func TestListUsersAuthenticated(t *testing.T) {
	h := newHarness(t)
	w := h.as(t, h.adminCookie, http.MethodGet, "/api/users", "")
	assertStatus(t, w, http.StatusOK)
	var users []map[string]any
	bodyJSON(t, w, &users)
	if len(users) == 0 {
		t.Error("expected at least one user")
	}
}

func TestListUsersUnauthenticated(t *testing.T) {
	h := newHarness(t)
	w := h.do(t, http.MethodGet, "/api/users", nil, "")
	assertStatus(t, w, http.StatusUnauthorized)
}

// ── Users — create ────────────────────────────────────────────────────────────

func TestCreateUserAdminValid(t *testing.T) {
	h := newHarness(t)
	w := h.as(t, h.adminCookie, http.MethodPost, "/api/users",
		`{"username":"jsmith","name":"Jane Smith","email":"jane@example.com","phone":"+15555550100",
		  "timezone":"America/Chicago","smsEnabled":true,"emailEnabled":true,
		  "isAdmin":false,"password":"password123"}`)
	assertStatus(t, w, http.StatusCreated)
	var user map[string]any
	bodyJSON(t, w, &user)
	if user["username"] != "jsmith" {
		t.Errorf("username: got %v", user["username"])
	}
}

func TestCreateUserRequiresAdmin(t *testing.T) {
	h := newHarness(t)

	// Create a normal (non-admin) user first
	hash, _ := auth.HashPassword("userpass")
	_, err := h.repo.CreateUser(context.Background(), model.User{
		Username: "normal", Name: "Normal User", IsAdmin: false, PasswordHash: hash,
		Timezone: "UTC",
	})
	if err != nil {
		t.Fatal(err)
	}
	normalCookie := h.login(t, "normal", "userpass")

	w := h.as(t, normalCookie, http.MethodPost, "/api/users",
		`{"username":"bob","name":"Bob","timezone":"UTC"}`)
	assertStatus(t, w, http.StatusForbidden)
}

func TestCreateUserUnauthenticated(t *testing.T) {
	h := newHarness(t)
	w := h.do(t, http.MethodPost, "/api/users", nil,
		`{"username":"bob","name":"Bob","timezone":"UTC"}`)
	assertStatus(t, w, http.StatusUnauthorized)
}

func TestCreateUserInvalidInputs(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		name string
		body string
	}{
		{"missing name", `{"username":"bob","timezone":"UTC"}`},
		{"invalid username pattern", `{"username":"b","name":"Bob","timezone":"UTC"}`},
		{"duplicate username", `{"username":"admin","name":"Dup","timezone":"UTC"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := h.as(t, h.adminCookie, http.MethodPost, "/api/users", tc.body)
			if w.Code < 400 {
				t.Errorf("%s: expected 4xx, got %d", tc.name, w.Code)
			}
		})
	}
}

// ── Users — get / update / delete ─────────────────────────────────────────────

func TestGetUser(t *testing.T) {
	h := newHarness(t)
	w := h.as(t, h.adminCookie, http.MethodGet,
		fmt.Sprintf("/api/users/%d", h.adminID), "")
	assertStatus(t, w, http.StatusOK)
}

func TestGetUserNotFound(t *testing.T) {
	h := newHarness(t)
	w := h.as(t, h.adminCookie, http.MethodGet, "/api/users/99999", "")
	assertStatus(t, w, http.StatusNotFound)
}

func TestGetUserUnauthenticated(t *testing.T) {
	h := newHarness(t)
	w := h.do(t, http.MethodGet, fmt.Sprintf("/api/users/%d", h.adminID), nil, "")
	assertStatus(t, w, http.StatusUnauthorized)
}

func TestUpdateUser(t *testing.T) {
	h := newHarness(t)
	w := h.as(t, h.adminCookie, http.MethodPut,
		fmt.Sprintf("/api/users/%d", h.adminID),
		`{"username":"admin","name":"Updated Name","timezone":"America/New_York",
		  "isAdmin":true,"smsEnabled":false,"emailEnabled":false}`)
	assertStatus(t, w, http.StatusOK)
	var user map[string]any
	bodyJSON(t, w, &user)
	if user["name"] != "Updated Name" {
		t.Errorf("name not updated: got %v", user["name"])
	}
}

// Normal user CAN update their own profile.
func TestUpdateUserSelfAllowed(t *testing.T) {
	h := newHarness(t)
	hash, _ := auth.HashPassword("p")
	u, _ := h.repo.CreateUser(context.Background(), model.User{
		Username: "reg", Name: "Reg User", IsAdmin: false, PasswordHash: hash, Timezone: "UTC",
	})
	cookie := h.login(t, "reg", "p")
	w := h.as(t, cookie, http.MethodPut,
		fmt.Sprintf("/api/users/%d", u.ID),
		`{"username":"reg","name":"Updated Name","email":"reg@example.com","phone":"",
		  "timezone":"America/New_York","isAdmin":false,"smsEnabled":true,"emailEnabled":true}`)
	assertStatus(t, w, http.StatusOK)
	var updated map[string]any
	bodyJSON(t, w, &updated)
	if updated["name"] != "Updated Name" {
		t.Errorf("name should be updated, got %v", updated["name"])
	}
}

// Normal user CANNOT change their own username.
func TestUpdateUserSelfCannotChangeUsername(t *testing.T) {
	h := newHarness(t)
	hash, _ := auth.HashPassword("p")
	_, _ = h.repo.CreateUser(context.Background(), model.User{
		Username: "reg2", Name: "Reg2", IsAdmin: false, PasswordHash: hash, Timezone: "UTC",
	})
	u, _ := h.repo.CreateUser(context.Background(), model.User{
		Username: "orig", Name: "Original", IsAdmin: false, PasswordHash: hash, Timezone: "UTC",
	})
	cookie := h.login(t, "orig", "p")
	// Try to change username to "newname"
	w := h.as(t, cookie, http.MethodPut,
		fmt.Sprintf("/api/users/%d", u.ID),
		`{"username":"newname","name":"Original","timezone":"UTC","isAdmin":false}`)
	assertStatus(t, w, http.StatusOK)
	var updated map[string]any
	bodyJSON(t, w, &updated)
	// Username must remain "orig" — server ignores the username field for non-admins
	if updated["username"] != "orig" {
		t.Errorf("username should not change for non-admin; got %v", updated["username"])
	}
}

// Normal user CANNOT promote themselves to admin.
func TestUpdateUserSelfCannotPromoteToAdmin(t *testing.T) {
	h := newHarness(t)
	hash, _ := auth.HashPassword("p")
	u, _ := h.repo.CreateUser(context.Background(), model.User{
		Username: "peasant", Name: "Peasant", IsAdmin: false, PasswordHash: hash, Timezone: "UTC",
	})
	cookie := h.login(t, "peasant", "p")
	w := h.as(t, cookie, http.MethodPut,
		fmt.Sprintf("/api/users/%d", u.ID),
		`{"username":"peasant","name":"Peasant","timezone":"UTC","isAdmin":true}`)
	assertStatus(t, w, http.StatusOK)
	var updated map[string]any
	bodyJSON(t, w, &updated)
	// isAdmin must stay false — server ignores it for non-admins
	if updated["isAdmin"] == true {
		t.Error("non-admin must not be able to set isAdmin=true on themselves")
	}
}

// Normal user CANNOT update another user's profile.
func TestUpdateOtherUserForbidden(t *testing.T) {
	h := newHarness(t)
	hash, _ := auth.HashPassword("p")
	attacker, _ := h.repo.CreateUser(context.Background(), model.User{
		Username: "attacker", Name: "Attacker", IsAdmin: false, PasswordHash: hash, Timezone: "UTC",
	})
	victim, _ := h.repo.CreateUser(context.Background(), model.User{
		Username: "victim2", Name: "Victim", IsAdmin: false, PasswordHash: hash, Timezone: "UTC",
	})
	_ = attacker
	cookie := h.login(t, "attacker", "p")
	w := h.as(t, cookie, http.MethodPut,
		fmt.Sprintf("/api/users/%d", victim.ID),
		`{"username":"victim2","name":"Hacked!","timezone":"UTC","isAdmin":false}`)
	assertStatus(t, w, http.StatusForbidden)
}

// Admin CAN update any user.
func TestAdminCanUpdateAnyUser(t *testing.T) {
	h := newHarness(t)
	hash, _ := auth.HashPassword("p")
	target, _ := h.repo.CreateUser(context.Background(), model.User{
		Username: "targetuser", Name: "Target", IsAdmin: false, PasswordHash: hash, Timezone: "UTC",
	})
	w := h.as(t, h.adminCookie, http.MethodPut,
		fmt.Sprintf("/api/users/%d", target.ID),
		`{"username":"targetuser","name":"Renamed by Admin","timezone":"UTC","isAdmin":false}`)
	assertStatus(t, w, http.StatusOK)
	var updated map[string]any
	bodyJSON(t, w, &updated)
	if updated["name"] != "Renamed by Admin" {
		t.Errorf("name: got %v", updated["name"])
	}
}

// Admin CAN change another user's isAdmin flag.
func TestAdminCanPromoteUser(t *testing.T) {
	h := newHarness(t)
	hash, _ := auth.HashPassword("p")
	target, _ := h.repo.CreateUser(context.Background(), model.User{
		Username: "tobeadmin", Name: "Future Admin", IsAdmin: false, PasswordHash: hash, Timezone: "UTC",
	})
	w := h.as(t, h.adminCookie, http.MethodPut,
		fmt.Sprintf("/api/users/%d", target.ID),
		`{"username":"tobeadmin","name":"Future Admin","timezone":"UTC","isAdmin":true}`)
	assertStatus(t, w, http.StatusOK)
	var updated map[string]any
	bodyJSON(t, w, &updated)
	if updated["isAdmin"] != true {
		t.Errorf("admin should be able to promote user, got isAdmin=%v", updated["isAdmin"])
	}
}

// Admin CANNOT remove their own isAdmin flag.
func TestAdminCannotDemoteThemselves(t *testing.T) {
	h := newHarness(t)
	w := h.as(t, h.adminCookie, http.MethodPut,
		fmt.Sprintf("/api/users/%d", h.adminID),
		`{"username":"admin","name":"Test Admin","timezone":"America/Chicago","isAdmin":false}`)
	assertStatus(t, w, http.StatusBadRequest)
}

func TestDeleteUserOther(t *testing.T) {
	h := newHarness(t)
	hash, _ := auth.HashPassword("p")
	u, _ := h.repo.CreateUser(context.Background(), model.User{
		Username: "target", Name: "Target", IsAdmin: false, PasswordHash: hash, Timezone: "UTC",
	})
	w := h.as(t, h.adminCookie, http.MethodDelete,
		fmt.Sprintf("/api/users/%d", u.ID), "")
	assertStatus(t, w, http.StatusNoContent)
}

func TestDeleteUserSelf(t *testing.T) {
	h := newHarness(t)
	// Admin cannot delete themselves
	w := h.as(t, h.adminCookie, http.MethodDelete,
		fmt.Sprintf("/api/users/%d", h.adminID), "")
	assertStatus(t, w, http.StatusBadRequest)
}

func TestDeleteUserNotFound(t *testing.T) {
	h := newHarness(t)
	w := h.as(t, h.adminCookie, http.MethodDelete, "/api/users/99999", "")
	assertStatus(t, w, http.StatusNotFound)
}

func TestDeleteUserRequiresAdmin(t *testing.T) {
	h := newHarness(t)
	hash, _ := auth.HashPassword("p")
	u, _ := h.repo.CreateUser(context.Background(), model.User{
		Username: "victim", Name: "V", IsAdmin: false, PasswordHash: hash, Timezone: "UTC",
	})
	cookie := h.login(t, "victim", "p")
	w := h.as(t, cookie, http.MethodDelete,
		fmt.Sprintf("/api/users/%d", u.ID), "")
	assertStatus(t, w, http.StatusForbidden)
}

// ── Users — set password ──────────────────────────────────────────────────────

func TestSetPassword(t *testing.T) {
	h := newHarness(t)
	hash, _ := auth.HashPassword("old")
	u, _ := h.repo.CreateUser(context.Background(), model.User{
		Username: "pwuser", Name: "PW User", IsAdmin: false, PasswordHash: hash, Timezone: "UTC",
	})
	w := h.as(t, h.adminCookie, http.MethodPut,
		fmt.Sprintf("/api/users/%d/password", u.ID),
		`{"password":"newpassword123"}`)
	assertStatus(t, w, http.StatusNoContent)

	// Verify new password works
	cookie := h.login(t, "pwuser", "newpassword123")
	if cookie == nil {
		t.Error("login with new password failed")
	}
}

func TestSetPasswordTooShort(t *testing.T) {
	h := newHarness(t)
	w := h.as(t, h.adminCookie, http.MethodPut,
		fmt.Sprintf("/api/users/%d/password", h.adminID),
		`{"password":"short"}`)
	assertStatus(t, w, http.StatusBadRequest)
}

func TestSetPasswordRequiresAdmin(t *testing.T) {
	h := newHarness(t)
	hash, _ := auth.HashPassword("p")
	u, _ := h.repo.CreateUser(context.Background(), model.User{
		Username: "notadmin", Name: "N", IsAdmin: false, PasswordHash: hash, Timezone: "UTC",
	})
	cookie := h.login(t, "notadmin", "p")
	w := h.as(t, cookie, http.MethodPut,
		fmt.Sprintf("/api/users/%d/password", u.ID),
		`{"password":"newpassword123"}`)
	assertStatus(t, w, http.StatusForbidden)
}

// ── Username case-insensitivity ───────────────────────────────────────────────

// TestLoginCaseInsensitive: logging in with a different casing of the username
// must succeed and return the original (case-preserved) username.
func TestLoginCaseInsensitive(t *testing.T) {
	h := newHarness(t)
	// admin was created with username "admin" (all lowercase in newHarness)
	for _, attempt := range []string{"ADMIN", "Admin", "aDmIn"} {
		w := h.do(t, http.MethodPost, "/api/auth/login", nil,
			fmt.Sprintf(`{"username":%q,"password":"adminpass"}`, attempt))
		assertStatus(t, w, http.StatusOK)
		var user map[string]any
		bodyJSON(t, w, &user)
		// Stored value must be preserved ("admin"), not the login-attempt casing.
		if user["username"] != "admin" {
			t.Errorf("login as %q: username in response = %v, want admin", attempt, user["username"])
		}
	}
}

// TestDuplicateUsernameIsCaseInsensitive: creating a user whose username
// differs only in case from an existing one must be rejected.
func TestDuplicateUsernameIsCaseInsensitive(t *testing.T) {
	h := newHarness(t)
	// "admin" already exists — try to create "ADMIN", "Admin", etc.
	for _, dup := range []string{"ADMIN", "Admin", "aDmIn"} {
		w := h.as(t, h.adminCookie, http.MethodPost, "/api/users",
			fmt.Sprintf(`{"username":%q,"name":"Dup","timezone":"UTC","password":"password123"}`, dup))
		if w.Code == http.StatusCreated {
			t.Errorf("username %q should be rejected as duplicate of 'admin', got 201", dup)
		}
	}
}

// ── Searches — helpers ────────────────────────────────────────────────────────

const validSearch = `{
	"title":"Test ORD→LAX",
	"cabinClass":"economy",
	"originAirport":"ORD",
	"destinationAirport":"LAX",
	"tripType":"one_way",
	"directOnly":false,
	"departureDate":"2026-10-14T00:00:00Z",
	"departureFlexDays":0,
	"returnFlexDays":0,
	"includeAirlines":[],
	"excludeAirlines":[],
	"active":true
}`

const validRoundTrip = `{
	"title":"RT ORD→LAX",
	"cabinClass":"business",
	"originAirport":"ORD",
	"destinationAirport":"LAX",
	"tripType":"round_trip",
	"directOnly":true,
	"departureDate":"2026-10-14T00:00:00Z",
	"departureFlexDays":1,
	"returnDate":"2026-10-19T00:00:00Z",
	"returnFlexDays":2,
	"includeAirlines":["AA","UA"],
	"excludeAirlines":["NK"],
	"active":true
}`

// createSearch is a helper that creates a search and returns its ID.
func createSearch(t *testing.T, h *harness, userID int64, body string) int64 {
	t.Helper()
	w := h.as(t, h.adminCookie, http.MethodPost,
		fmt.Sprintf("/api/users/%d/searches", userID), body)
	assertStatus(t, w, http.StatusCreated)
	var s map[string]any
	bodyJSON(t, w, &s)
	return int64(s["id"].(float64))
}

// ── Searches — list / create ──────────────────────────────────────────────────

func TestListSearchesAuthenticated(t *testing.T) {
	h := newHarness(t)
	createSearch(t, h, h.adminID, validSearch)
	w := h.as(t, h.adminCookie, http.MethodGet,
		fmt.Sprintf("/api/users/%d/searches", h.adminID), "")
	assertStatus(t, w, http.StatusOK)
	var searches []map[string]any
	bodyJSON(t, w, &searches)
	if len(searches) == 0 {
		t.Error("expected at least one search")
	}
}

func TestListSearchesUnauthenticated(t *testing.T) {
	h := newHarness(t)
	w := h.do(t, http.MethodGet,
		fmt.Sprintf("/api/users/%d/searches", h.adminID), nil, "")
	assertStatus(t, w, http.StatusUnauthorized)
}

func TestCreateSearchOneWay(t *testing.T) {
	h := newHarness(t)
	w := h.as(t, h.adminCookie, http.MethodPost,
		fmt.Sprintf("/api/users/%d/searches", h.adminID), validSearch)
	assertStatus(t, w, http.StatusCreated)
	var s map[string]any
	bodyJSON(t, w, &s)
	if s["cabinClass"] != "economy" {
		t.Errorf("cabinClass: got %v", s["cabinClass"])
	}
}

func TestCreateSearchRoundTrip(t *testing.T) {
	h := newHarness(t)
	w := h.as(t, h.adminCookie, http.MethodPost,
		fmt.Sprintf("/api/users/%d/searches", h.adminID), validRoundTrip)
	assertStatus(t, w, http.StatusCreated)
}

func TestCreateSearchInvalidInputs(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		name string
		body string
	}{
		{"missing title", `{"cabinClass":"economy","originAirport":"ORD","destinationAirport":"LAX","tripType":"one_way","departureDate":"2026-10-14T00:00:00Z","departureFlexDays":0,"returnFlexDays":0,"includeAirlines":[],"excludeAirlines":[],"active":true}`},
		{"bad origin airport", `{"title":"T","cabinClass":"economy","originAirport":"XX","destinationAirport":"LAX","tripType":"one_way","departureDate":"2026-10-14T00:00:00Z","departureFlexDays":0,"returnFlexDays":0,"includeAirlines":[],"excludeAirlines":[],"active":true}`},
		{"bad cabin class", `{"title":"T","cabinClass":"coach","originAirport":"ORD","destinationAirport":"LAX","tripType":"one_way","departureDate":"2026-10-14T00:00:00Z","departureFlexDays":0,"returnFlexDays":0,"includeAirlines":[],"excludeAirlines":[],"active":true}`},
		{"round_trip missing return", `{"title":"T","cabinClass":"economy","originAirport":"ORD","destinationAirport":"LAX","tripType":"round_trip","departureDate":"2026-10-14T00:00:00Z","departureFlexDays":0,"returnFlexDays":0,"includeAirlines":[],"excludeAirlines":[],"active":true}`},
		{"return before departure", `{"title":"T","cabinClass":"economy","originAirport":"ORD","destinationAirport":"LAX","tripType":"round_trip","departureDate":"2026-10-14T00:00:00Z","returnDate":"2026-10-13T00:00:00Z","departureFlexDays":0,"returnFlexDays":0,"includeAirlines":[],"excludeAirlines":[],"active":true}`},
		{"airline in both lists", `{"title":"T","cabinClass":"economy","originAirport":"ORD","destinationAirport":"LAX","tripType":"one_way","departureDate":"2026-10-14T00:00:00Z","departureFlexDays":0,"returnFlexDays":0,"includeAirlines":["AA"],"excludeAirlines":["AA"],"active":true}`},
		{"flex days out of range", `{"title":"T","cabinClass":"economy","originAirport":"ORD","destinationAirport":"LAX","tripType":"one_way","departureDate":"2026-10-14T00:00:00Z","departureFlexDays":5,"returnFlexDays":0,"includeAirlines":[],"excludeAirlines":[],"active":true}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := h.as(t, h.adminCookie, http.MethodPost,
				fmt.Sprintf("/api/users/%d/searches", h.adminID), tc.body)
			if w.Code < 400 {
				t.Errorf("%s: expected 4xx, got %d (body: %s)", tc.name, w.Code, w.Body.String())
			}
		})
	}
}

func TestCreateSearchUnauthenticated(t *testing.T) {
	h := newHarness(t)
	w := h.do(t, http.MethodPost,
		fmt.Sprintf("/api/users/%d/searches", h.adminID), nil, validSearch)
	assertStatus(t, w, http.StatusUnauthorized)
}

// ── Searches — get / update / delete ─────────────────────────────────────────

func TestGetSearch(t *testing.T) {
	h := newHarness(t)
	id := createSearch(t, h, h.adminID, validSearch)
	w := h.as(t, h.adminCookie, http.MethodGet,
		fmt.Sprintf("/api/searches/%d", id), "")
	assertStatus(t, w, http.StatusOK)
	var s map[string]any
	bodyJSON(t, w, &s)
	if s["originAirport"] != "ORD" {
		t.Errorf("originAirport: got %v", s["originAirport"])
	}
}

func TestGetSearchNotFound(t *testing.T) {
	h := newHarness(t)
	w := h.as(t, h.adminCookie, http.MethodGet, "/api/searches/99999", "")
	assertStatus(t, w, http.StatusNotFound)
}

func TestGetSearchUnauthenticated(t *testing.T) {
	h := newHarness(t)
	id := createSearch(t, h, h.adminID, validSearch)
	w := h.do(t, http.MethodGet, fmt.Sprintf("/api/searches/%d", id), nil, "")
	assertStatus(t, w, http.StatusUnauthorized)
}

func TestUpdateSearch(t *testing.T) {
	h := newHarness(t)
	id := createSearch(t, h, h.adminID, validSearch)
	updated := strings.Replace(validSearch, `"Test ORD→LAX"`, `"Updated Title"`, 1)
	w := h.as(t, h.adminCookie, http.MethodPut,
		fmt.Sprintf("/api/searches/%d", id), updated)
	assertStatus(t, w, http.StatusOK)
	var s map[string]any
	bodyJSON(t, w, &s)
	if s["title"] != "Updated Title" {
		t.Errorf("title: got %v", s["title"])
	}
}

func TestUpdateSearchNotFound(t *testing.T) {
	h := newHarness(t)
	w := h.as(t, h.adminCookie, http.MethodPut, "/api/searches/99999", validSearch)
	assertStatus(t, w, http.StatusNotFound)
}

func TestDeleteSearch(t *testing.T) {
	h := newHarness(t)
	id := createSearch(t, h, h.adminID, validSearch)
	w := h.as(t, h.adminCookie, http.MethodDelete,
		fmt.Sprintf("/api/searches/%d", id), "")
	assertStatus(t, w, http.StatusNoContent)

	// Confirm it's gone
	w = h.as(t, h.adminCookie, http.MethodGet,
		fmt.Sprintf("/api/searches/%d", id), "")
	assertStatus(t, w, http.StatusNotFound)
}

func TestDeleteSearchNotFound(t *testing.T) {
	h := newHarness(t)
	w := h.as(t, h.adminCookie, http.MethodDelete, "/api/searches/99999", "")
	assertStatus(t, w, http.StatusNotFound)
}

func TestDeleteSearchUnauthenticated(t *testing.T) {
	h := newHarness(t)
	id := createSearch(t, h, h.adminID, validSearch)
	w := h.do(t, http.MethodDelete,
		fmt.Sprintf("/api/searches/%d", id), nil, "")
	assertStatus(t, w, http.StatusUnauthorized)
}

// ── Searches — run / snapshots ────────────────────────────────────────────────

func TestRunSearch(t *testing.T) {
	h := newHarness(t)
	id := createSearch(t, h, h.adminID, validSearch)
	w := h.as(t, h.adminCookie, http.MethodPost,
		fmt.Sprintf("/api/searches/%d/run", id), "")
	assertStatus(t, w, http.StatusOK)
	var result map[string]any
	bodyJSON(t, w, &result)
	if _, ok := result["summary"]; !ok {
		t.Error("run result missing 'summary' field")
	}
}

func TestRunSearchNotFound(t *testing.T) {
	h := newHarness(t)
	w := h.as(t, h.adminCookie, http.MethodPost, "/api/searches/99999/run", "")
	assertStatus(t, w, http.StatusInternalServerError) // service returns not-found as error
}

func TestRunSearchUnauthenticated(t *testing.T) {
	h := newHarness(t)
	id := createSearch(t, h, h.adminID, validSearch)
	w := h.do(t, http.MethodPost,
		fmt.Sprintf("/api/searches/%d/run", id), nil, "")
	assertStatus(t, w, http.StatusUnauthorized)
}

func TestListSnapshots(t *testing.T) {
	h := newHarness(t)
	id := createSearch(t, h, h.adminID, validSearch)

	// Run the search first to generate a snapshot
	h.as(t, h.adminCookie, http.MethodPost,
		fmt.Sprintf("/api/searches/%d/run", id), "")

	w := h.as(t, h.adminCookie, http.MethodGet,
		fmt.Sprintf("/api/searches/%d/snapshots", id), "")
	assertStatus(t, w, http.StatusOK)
	var snaps []map[string]any
	bodyJSON(t, w, &snaps)
	if len(snaps) == 0 {
		t.Error("expected at least one snapshot after running search")
	}
}

func TestListSnapshotsEmpty(t *testing.T) {
	h := newHarness(t)
	id := createSearch(t, h, h.adminID, validSearch)
	w := h.as(t, h.adminCookie, http.MethodGet,
		fmt.Sprintf("/api/searches/%d/snapshots", id), "")
	assertStatus(t, w, http.StatusOK)
	// Body should be valid JSON (null or empty array)
	body := w.Body.String()
	if body != "null\n" && body != "[]\n" {
		// Verify it's at least valid JSON
		var snaps []any
		if err := json.Unmarshal(w.Body.Bytes(), &snaps); err != nil && w.Body.String() != "null\n" {
			t.Errorf("unexpected body: %s", body)
		}
	}
}

func TestListSnapshotsUnauthenticated(t *testing.T) {
	h := newHarness(t)
	id := createSearch(t, h, h.adminID, validSearch)
	w := h.do(t, http.MethodGet,
		fmt.Sprintf("/api/searches/%d/snapshots", id), nil, "")
	assertStatus(t, w, http.StatusUnauthorized)
}

// ── Per-user search limit ─────────────────────────────────────────────────────

func TestSearchLimitEnforced(t *testing.T) {
	h := newHarness(t)
	// Create 20 searches
	for i := range 20 {
		body := strings.Replace(validSearch, "Test ORD→LAX", fmt.Sprintf("Route %d", i), 1)
		w := h.as(t, h.adminCookie, http.MethodPost,
			fmt.Sprintf("/api/users/%d/searches", h.adminID), body)
		assertStatus(t, w, http.StatusCreated)
	}
	// 21st should be rejected
	w := h.as(t, h.adminCookie, http.MethodPost,
		fmt.Sprintf("/api/users/%d/searches", h.adminID), validSearch)
	if w.Code == http.StatusCreated {
		t.Error("expected rejection at 21st search, got 201")
	}
}
