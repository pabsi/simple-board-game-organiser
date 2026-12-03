package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pabsi/simple-board-game-organiser/internal/db/dbtest"
)

var stubSPA = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("spa"))
})

// newTestHandler returns an API handler backed by a fresh in-memory database.
func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	return NewHandler(dbtest.New(t), stubSPA)
}

// do sends a request with an optional JSON body (a string is sent verbatim).
func do(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	switch b := body.(type) {
	case nil:
	case string:
		buf.WriteString(b)
	default:
		if err := json.NewEncoder(&buf).Encode(b); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// decode decodes the response body into v, failing on error.
func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(rec.Body).Decode(&v); err != nil {
		t.Fatalf("decode %T: %v", v, err)
	}
	return v
}

// expect fails unless the response has the given status.
func expect(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, status, strings.TrimSpace(rec.Body.String()))
	}
}

// expectError fails unless the response has the given status and error code.
func expectError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) apiError {
	t.Helper()
	expect(t, rec, status)
	body := decode[errorBody](t, rec)
	if body.Error.Code != code {
		t.Fatalf("error.code = %q, want %q (message: %s)", body.Error.Code, code, body.Error.Message)
	}
	return body.Error
}

// completeSetup runs the setup wizard with the given member names.
func completeSetup(t *testing.T, h http.Handler, names ...string) []memberJSON {
	t.Helper()
	members := make([]map[string]any, len(names))
	for i, n := range names {
		members[i] = map[string]any{"name": n}
	}
	rec := do(t, h, http.MethodPost, "/api/setup", map[string]any{"members": members})
	expect(t, rec, http.StatusCreated)
	return decode[setupResponse](t, rec).Members
}
