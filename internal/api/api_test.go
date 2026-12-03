package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pabsi/simple-board-game-organiser/internal/db/dbtest"
)

var stubSPA = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("spa"))
})

func TestHealthz(t *testing.T) {
	rec := httptest.NewRecorder()
	NewHandler(dbtest.New(t), stubSPA).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["status"] != "ok" {
		t.Errorf("status field = %q, want ok", body["status"])
	}
}

func TestUnknownAPIRouteReturnsJSON404(t *testing.T) {
	rec := httptest.NewRecorder()
	NewHandler(dbtest.New(t), stubSPA).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/does-not-exist", nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	var body errorBody
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Error.Code != "not_found" {
		t.Errorf("error.code = %q, want not_found", body.Error.Code)
	}
}

func TestOtherGETRoutesGoToSPA(t *testing.T) {
	rec := httptest.NewRecorder()
	NewHandler(dbtest.New(t), stubSPA).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/games/42", nil))

	if rec.Code != http.StatusOK || rec.Body.String() != "spa" {
		t.Errorf("got %d %q, want 200 \"spa\"", rec.Code, rec.Body.String())
	}
}

func TestNonGETOutsideAPIIsRejected(t *testing.T) {
	rec := httptest.NewRecorder()
	NewHandler(dbtest.New(t), stubSPA).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/games", nil))

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", rec.Code)
	}
}

func TestHealthzReportsDatabaseFailure(t *testing.T) {
	conn := dbtest.New(t)
	conn.Close()

	rec := httptest.NewRecorder()
	NewHandler(conn, stubSPA).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	var body errorBody
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Error.Code != "db_unavailable" {
		t.Errorf("error.code = %q, want db_unavailable", body.Error.Code)
	}
}
