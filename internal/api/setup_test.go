package api

import (
	"net/http"
	"testing"
)

func setupStatusOf(t *testing.T, h http.Handler) bool {
	t.Helper()
	rec := do(t, h, http.MethodGet, "/api/setup/status", nil)
	expect(t, rec, http.StatusOK)
	return decode[map[string]bool](t, rec)["completed"]
}

func TestSetupFlow(t *testing.T) {
	h := newTestHandler(t)

	if setupStatusOf(t, h) {
		t.Fatal("setup completed on a fresh database")
	}

	rec := do(t, h, http.MethodPost, "/api/setup", map[string]any{
		"members": []map[string]any{
			{"name": "  Ana  ", "color": "#E11D48"},
			{"name": "Luis"},
		},
	})
	expect(t, rec, http.StatusCreated)
	resp := decode[setupResponse](t, rec)
	if !resp.Completed || len(resp.Members) != 2 {
		t.Fatalf("response = %+v, want completed with 2 members", resp)
	}
	if ana := resp.Members[0]; ana.Name != "Ana" || ana.Color == nil || *ana.Color != "#e11d48" {
		t.Errorf("first member = %+v, want trimmed name and lower-case colour", ana)
	}

	if !setupStatusOf(t, h) {
		t.Fatal("setup not completed after POST /api/setup")
	}

	// R1: setup runs only once.
	rec = do(t, h, http.MethodPost, "/api/setup", map[string]any{"members": []map[string]any{{"name": "Eva"}}})
	expectError(t, rec, http.StatusConflict, "setup_already_completed")
}

func TestSetupValidation(t *testing.T) {
	tests := []struct {
		name   string
		body   map[string]any
		fields map[string]string
	}{
		{
			name:   "no members",
			body:   map[string]any{"members": []any{}},
			fields: map[string]string{"members": "required"},
		},
		{
			name:   "blank name and bad colour",
			body:   map[string]any{"members": []map[string]any{{"name": " "}, {"name": "Ana", "color": "red"}}},
			fields: map[string]string{"members.0.name": "required", "members.1.color": "invalid"},
		},
		{
			name:   "duplicate names ignoring case",
			body:   map[string]any{"members": []map[string]any{{"name": "Ana"}, {"name": "ana"}}},
			fields: map[string]string{"members.1.name": "duplicate"},
		},
		{
			name:   "name too long",
			body:   map[string]any{"members": []map[string]any{{"name": "123456789012345678901234567890123456789012345678901"}}},
			fields: map[string]string{"members.0.name": "too_long"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newTestHandler(t)
			e := expectError(t, do(t, h, http.MethodPost, "/api/setup", tt.body), http.StatusBadRequest, "validation_failed")
			if len(e.Fields) != len(tt.fields) {
				t.Errorf("fields = %v, want %v", e.Fields, tt.fields)
			}
			for k, v := range tt.fields {
				if e.Fields[k] != v {
					t.Errorf("fields[%q] = %q, want %q (all: %v)", k, e.Fields[k], v, e.Fields)
				}
			}
			if setupStatusOf(t, h) {
				t.Error("setup completed despite validation failure")
			}
		})
	}
}

func TestWritesRequireSetup(t *testing.T) {
	h := newTestHandler(t)

	// R1: writes other than setup are rejected before setup...
	expectError(t, do(t, h, http.MethodPost, "/api/members", map[string]any{"name": "Ana"}), http.StatusConflict, "setup_required")
	expectError(t, do(t, h, http.MethodPatch, "/api/members/1", map[string]any{"name": "Ana"}), http.StatusConflict, "setup_required")

	// ...reads are allowed...
	expect(t, do(t, h, http.MethodGet, "/api/members", nil), http.StatusOK)

	// ...and writes work afterwards.
	completeSetup(t, h, "Luis")
	expect(t, do(t, h, http.MethodPost, "/api/members", map[string]any{"name": "Ana"}), http.StatusCreated)
}
