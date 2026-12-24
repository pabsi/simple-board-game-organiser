package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pabsi/simple-board-game-organiser/internal/db/dbtest"
)

func TestHealthz(t *testing.T) {
	rec := do(t, newTestHandler(t), http.MethodGet, "/healthz", nil)

	expect(t, rec, http.StatusOK)
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if body := decode[map[string]string](t, rec); body["status"] != "ok" {
		t.Errorf("status field = %q, want ok", body["status"])
	}
}

func TestHealthzReportsDatabaseFailure(t *testing.T) {
	conn := dbtest.New(t)
	conn.Close()

	rec := do(t, newRawHandler(t, conn, "", ""), http.MethodGet, "/healthz", nil)
	expectError(t, rec, http.StatusServiceUnavailable, "db_unavailable")
}

func TestUnknownAPIRouteReturnsJSON404(t *testing.T) {
	rec := do(t, newTestHandler(t), http.MethodGet, "/api/does-not-exist", nil)
	expectError(t, rec, http.StatusNotFound, "not_found")
}

func TestOtherGETRoutesGoToSPA(t *testing.T) {
	rec := do(t, newTestHandler(t), http.MethodGet, "/games/42", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "spa" {
		t.Errorf("got %d %q, want 200 \"spa\"", rec.Code, rec.Body.String())
	}
}

func TestNonGETOutsideAPIIsRejected(t *testing.T) {
	rec := do(t, newTestHandler(t), http.MethodPost, "/games", nil)
	expect(t, rec, http.StatusMethodNotAllowed)
}

func TestInvalidJSON(t *testing.T) {
	h := newTestHandler(t)
	for name, body := range map[string]string{
		"malformed":     `{"members": [`,
		"unknown field": `{"members": [{"name": "Ana"}], "extra": 1}`,
		"two objects":   `{"members": []} {}`,
	} {
		t.Run(name, func(t *testing.T) {
			expectError(t, do(t, h, http.MethodPost, "/api/setup", body), http.StatusBadRequest, "invalid_json")
		})
	}
}

func TestCrossSiteWritesAreRejected(t *testing.T) {
	h := newTestHandler(t)
	for site, want := range map[string]int{"cross-site": http.StatusForbidden, "same-origin": http.StatusCreated} {
		// A text/plain POST is sent by browsers without a CORS preflight.
		req := httptest.NewRequest(http.MethodPost, "/api/setup", strings.NewReader(`{"members": [{"name": "Ana"}]}`))
		req.Header.Set("Content-Type", "text/plain")
		req.Header.Set("Sec-Fetch-Site", site)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("Sec-Fetch-Site %s: status %d, want %d", site, rec.Code, want)
		}
	}
}
