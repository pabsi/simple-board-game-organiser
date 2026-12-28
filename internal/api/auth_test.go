package api

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/pabsi/simple-board-game-organiser/internal/db/dbtest"
)

type adminStatusJSON struct {
	PasswordSet bool `json:"password_set"`
	FromEnv     bool `json:"from_env"`
	LoggedIn    bool `json:"logged_in"`
}

func adminStatusOf(t *testing.T, h http.Handler) adminStatusJSON {
	t.Helper()
	rec := do(t, h, http.MethodGet, "/api/admin/status", nil)
	expect(t, rec, http.StatusOK)
	return decode[adminStatusJSON](t, rec)
}

func TestPasswordHash(t *testing.T) {
	hash, err := hashPassword("pässwörd")
	if err != nil {
		t.Fatal(err)
	}
	if !checkPassword(hash, "pässwörd") || checkPassword(hash, "password") || checkPassword(hash, "") || checkPassword("garbage", "pässwörd") {
		t.Error("checkPassword accepted a wrong password or rejected the right one")
	}
}

// Without ADMIN_PASSWORD, setup requires a password and it protects the admin API.
func TestAdminPasswordFromSetup(t *testing.T) {
	h := newRawHandler(t, dbtest.New(t), "", "")

	setup := func(body map[string]any) *httptest.ResponseRecorder {
		return do(t, h, http.MethodPost, "/api/setup", body)
	}
	e := expectError(t, setup(map[string]any{"members": []map[string]any{{"name": "Ana"}}}), http.StatusBadRequest, "validation_failed")
	if e.Fields["admin_password"] != "required" {
		t.Errorf("fields = %v, want admin_password: required", e.Fields)
	}
	expect(t, setup(map[string]any{"members": []map[string]any{{"name": "Ana"}}, "admin_password": "pw1"}), http.StatusCreated)

	if st := adminStatusOf(t, h); !st.PasswordSet || st.FromEnv || st.LoggedIn {
		t.Errorf("status = %+v, want set, not from env, logged out", st)
	}
	expectError(t, do(t, h, http.MethodGet, "/api/admin/settings", nil), http.StatusUnauthorized, "admin_login_required")
	expectError(t, do(t, h, http.MethodPost, "/api/members", map[string]any{"name": "Eva"}), http.StatusUnauthorized, "admin_login_required")
	expectError(t, do(t, h, http.MethodPatch, "/api/members/1", map[string]any{"name": "Eva"}), http.StatusUnauthorized, "admin_login_required")
	expectError(t, do(t, h, http.MethodDelete, "/api/members/1", nil), http.StatusUnauthorized, "admin_login_required")
	expectError(t, do(t, h, http.MethodPost, "/api/games/1/fetch-image", nil), http.StatusUnauthorized, "admin_login_required")
	for _, r := range []struct{ method, path string }{
		{http.MethodPost, "/api/games"}, {http.MethodPatch, "/api/games/1"}, {http.MethodDelete, "/api/games/1"},
		{http.MethodPut, "/api/games/1/ratings/1"}, {http.MethodDelete, "/api/games/1/ratings/1"},
		{http.MethodPost, "/api/sessions"}, {http.MethodPatch, "/api/sessions/1"}, {http.MethodDelete, "/api/sessions/1"},
	} {
		expectError(t, do(t, h, r.method, r.path, map[string]any{}), http.StatusUnauthorized, "admin_login_required")
	}
	expectError(t, do(t, h, http.MethodPost, "/api/admin/login", map[string]any{"password": "nope"}), http.StatusUnauthorized, "wrong_password")
	// Reading players stays open: the session form needs them.
	expect(t, do(t, h, http.MethodGet, "/api/members", nil), http.StatusOK)

	admin := withCookie(h, login(t, h, "pw1"))
	if st := adminStatusOf(t, admin); !st.LoggedIn {
		t.Errorf("status = %+v, want logged in", st)
	}
	expect(t, do(t, admin, http.MethodGet, "/api/admin/settings", nil), http.StatusOK)

	// Changing it needs the current password, and logs out other sessions.
	other := withCookie(h, login(t, h, "pw1"))
	change := func(hh http.Handler, current, next string) *httptest.ResponseRecorder {
		return do(t, hh, http.MethodPut, "/api/admin/password", map[string]any{"current_password": current, "new_password": next})
	}
	expectError(t, change(h, "pw1", "pw2"), http.StatusUnauthorized, "admin_login_required")
	if e := expectError(t, change(admin, "nope", "pw2"), http.StatusBadRequest, "validation_failed"); e.Fields["current_password"] != "wrong_password" {
		t.Errorf("fields = %v", e.Fields)
	}
	if e := expectError(t, change(admin, "pw1", ""), http.StatusBadRequest, "validation_failed"); e.Fields["new_password"] != "required" {
		t.Errorf("fields = %v", e.Fields)
	}
	rec := change(admin, "pw1", "pw2")
	expect(t, rec, http.StatusNoContent)
	expect(t, do(t, withCookie(h, sessionCookie(t, rec)), http.MethodGet, "/api/admin/settings", nil), http.StatusOK)
	expectError(t, do(t, other, http.MethodGet, "/api/admin/settings", nil), http.StatusUnauthorized, "admin_login_required")
	login(t, h, "pw2")
}

// Installs from before the admin password: locked until one is set, which needs no login.
func TestAdminPasswordNotSet(t *testing.T) {
	conn := dbtest.New(t)
	h := newRawHandler(t, conn, "", "")
	if _, err := conn.Exec(`INSERT INTO settings (key, value) VALUES ('setup_completed', 'true')`); err != nil {
		t.Fatal(err)
	}
	if st := adminStatusOf(t, h); st.PasswordSet {
		t.Errorf("status = %+v, want no password", st)
	}
	expectError(t, do(t, h, http.MethodGet, "/api/admin/settings", nil), http.StatusForbidden, "admin_password_not_set")
	expectError(t, do(t, h, http.MethodPost, "/api/admin/login", map[string]any{"password": ""}), http.StatusForbidden, "admin_password_not_set")
	if e := expectError(t, do(t, h, http.MethodPut, "/api/admin/password", map[string]any{"new_password": ""}), http.StatusBadRequest, "validation_failed"); e.Fields["new_password"] != "required" {
		t.Errorf("fields = %v", e.Fields)
	}
	rec := do(t, h, http.MethodPut, "/api/admin/password", map[string]any{"new_password": "first"})
	expect(t, rec, http.StatusNoContent)
	expect(t, do(t, withCookie(h, sessionCookie(t, rec)), http.MethodGet, "/api/admin/settings", nil), http.StatusOK)
	// Now set: a second "first password" without login is refused.
	expectError(t, do(t, h, http.MethodPut, "/api/admin/password", map[string]any{"new_password": "mine"}), http.StatusUnauthorized, "admin_login_required")
}

// ADMIN_PASSWORD wins: setup skips the password and it cannot be changed in the app.
func TestAdminPasswordFromEnv(t *testing.T) {
	h := newRawHandler(t, dbtest.New(t), "", testAdminPassword)
	rec := do(t, h, http.MethodGet, "/api/setup/status", nil)
	if st := decode[map[string]bool](t, rec); !st["admin_password_from_env"] {
		t.Errorf("setup status = %v, want admin_password_from_env", st)
	}
	completeSetup(t, h, "Ana")
	if st := adminStatusOf(t, h); !st.PasswordSet || !st.FromEnv {
		t.Errorf("status = %+v, want set from env", st)
	}
	admin := asAdmin(t, h)
	expectError(t, do(t, admin, http.MethodPut, "/api/admin/password", map[string]any{"current_password": testAdminPassword, "new_password": "x"}), http.StatusConflict, "password_from_env")
}

func TestAdminSessionExpires(t *testing.T) {
	hash, _ := hashPassword("pw")
	req := func(issued time.Time) *http.Request {
		r, _ := http.NewRequest(http.MethodGet, "/", nil)
		v := strconv.FormatInt(issued.Unix(), 10)
		r.AddCookie(&http.Cookie{Name: adminCookie, Value: v + "." + sessionMAC(hash, v)})
		return r
	}
	if !loggedIn(req(time.Now()), hash) {
		t.Error("fresh session rejected")
	}
	if loggedIn(req(time.Now().Add(-adminSessionTTL-time.Minute)), hash) {
		t.Error("expired session accepted")
	}
	other, _ := hashPassword("pw")
	if loggedIn(req(time.Now()), other) {
		t.Error("session accepted after the password changed")
	}
}

func TestAdminLogout(t *testing.T) {
	h := newRawHandler(t, dbtest.New(t), "", testAdminPassword)
	completeSetup(t, h, "Ana")
	rec := do(t, asAdmin(t, h), http.MethodPost, "/api/admin/logout", nil)
	expect(t, rec, http.StatusNoContent)
	if c := sessionCookie(t, rec); c.MaxAge >= 0 || c.Path != "/api/" {
		t.Errorf("cookie = %+v, want deleted on /api/", c)
	}
}
