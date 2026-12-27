package api

import (
	"fmt"
	"net/http"
	"testing"
)

func listMembers(t *testing.T, h http.Handler, query string) []memberJSON {
	t.Helper()
	rec := do(t, h, http.MethodGet, "/api/members"+query, nil)
	expect(t, rec, http.StatusOK)
	return decode[[]memberJSON](t, rec)
}

func names(ms []memberJSON) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.Name
	}
	return out
}

func TestListMembersEmptyIsArray(t *testing.T) {
	rec := do(t, newTestHandler(t), http.MethodGet, "/api/members", nil)
	expect(t, rec, http.StatusOK)
	if got := rec.Body.String(); got != "[]\n" {
		t.Errorf("body = %q, want []", got)
	}
}

func TestCreateMember(t *testing.T) {
	h := newTestHandler(t)
	completeSetup(t, h, "Luis")

	rec := do(t, h, http.MethodPost, "/api/members", map[string]any{"name": "Ana", "color": "#00AA00"})
	expect(t, rec, http.StatusCreated)
	m := decode[memberJSON](t, rec)
	if m.ID == 0 || m.Name != "Ana" || m.Color == nil || *m.Color != "#00aa00" || m.ArchivedAt != nil || m.CreatedAt == "" || m.FamilyMember {
		t.Errorf("created member = %+v", m)
	}

	// family_member is set at creation, and PATCH can change it.
	rec = do(t, h, http.MethodPost, "/api/members", map[string]any{"name": "Eva", "family_member": true})
	expect(t, rec, http.StatusCreated)
	eva := decode[memberJSON](t, rec)
	if !eva.FamilyMember {
		t.Errorf("created member = %+v, want family_member", eva)
	}
	rec = do(t, h, http.MethodPatch, fmt.Sprintf("/api/members/%d", eva.ID), map[string]any{"family_member": false})
	expect(t, rec, http.StatusOK)
	if m := decode[memberJSON](t, rec); m.FamilyMember || m.Name != "Eva" {
		t.Errorf("updated member = %+v, want Eva out of the family", m)
	}

	expectError(t, do(t, h, http.MethodPost, "/api/members", map[string]any{"name": "LUIS"}), http.StatusConflict, "member_name_taken")
	e := expectError(t, do(t, h, http.MethodPost, "/api/members", map[string]any{"name": ""}), http.StatusBadRequest, "validation_failed")
	if e.Fields["name"] != "required" {
		t.Errorf("fields = %v, want name: required", e.Fields)
	}

	if got := fmt.Sprint(names(listMembers(t, h, ""))); got != "[Ana Eva Luis]" {
		t.Errorf("members = %s, want [Ana Eva Luis] (ordered by name)", got)
	}
}

func TestUpdateMember(t *testing.T) {
	h := newTestHandler(t)
	ms := completeSetup(t, h, "Ana", "Luis")
	ana, luis := ms[0], ms[1]
	path := fmt.Sprintf("/api/members/%d", ana.ID)

	t.Run("rename and recolour", func(t *testing.T) {
		rec := do(t, h, http.MethodPatch, path, map[string]any{"name": "Ana María", "color": "#123ABC"})
		expect(t, rec, http.StatusOK)
		m := decode[memberJSON](t, rec)
		if m.Name != "Ana María" || m.Color == nil || *m.Color != "#123abc" {
			t.Errorf("updated = %+v", m)
		}
	})

	t.Run("absent fields are unchanged, null clears colour", func(t *testing.T) {
		rec := do(t, h, http.MethodPatch, path, `{"color": null}`)
		expect(t, rec, http.StatusOK)
		m := decode[memberJSON](t, rec)
		if m.Name != "Ana María" || m.Color != nil {
			t.Errorf("updated = %+v, want name kept and colour cleared", m)
		}
	})

	t.Run("name clash", func(t *testing.T) {
		expectError(t, do(t, h, http.MethodPatch, path, map[string]any{"name": "luis"}), http.StatusConflict, "member_name_taken")
	})

	t.Run("validation", func(t *testing.T) {
		e := expectError(t, do(t, h, http.MethodPatch, path, map[string]any{"name": " ", "color": "#12"}), http.StatusBadRequest, "validation_failed")
		if e.Fields["name"] != "required" || e.Fields["color"] != "invalid" {
			t.Errorf("fields = %v", e.Fields)
		}
	})

	t.Run("archive and unarchive (R2)", func(t *testing.T) {
		rec := do(t, h, http.MethodPatch, path, map[string]any{"archived": true})
		expect(t, rec, http.StatusOK)
		m := decode[memberJSON](t, rec)
		if m.ArchivedAt == nil {
			t.Fatalf("archived_at = nil after archiving")
		}
		archivedAt := *m.ArchivedAt

		// Archiving again keeps the original timestamp.
		m = decode[memberJSON](t, do(t, h, http.MethodPatch, path, map[string]any{"archived": true}))
		if m.ArchivedAt == nil || *m.ArchivedAt != archivedAt {
			t.Errorf("archived_at changed on re-archive: %v -> %v", archivedAt, m.ArchivedAt)
		}

		if got := fmt.Sprint(names(listMembers(t, h, "?archived=true"))); got != "[Ana María]" {
			t.Errorf("archived = %s", got)
		}
		if got := fmt.Sprint(names(listMembers(t, h, "?archived=false"))); got != "[Luis]" {
			t.Errorf("active = %s", got)
		}
		if got := len(listMembers(t, h, "")); got != 2 {
			t.Errorf("all members = %d, want 2", got)
		}

		m = decode[memberJSON](t, do(t, h, http.MethodPatch, path, map[string]any{"archived": false}))
		if m.ArchivedAt != nil {
			t.Errorf("archived_at = %v after unarchiving", *m.ArchivedAt)
		}
	})

	t.Run("cannot archive the last active member", func(t *testing.T) {
		expect(t, do(t, h, http.MethodPatch, path, map[string]any{"archived": true}), http.StatusOK)
		luisPath := fmt.Sprintf("/api/members/%d", luis.ID)
		expectError(t, do(t, h, http.MethodPatch, luisPath, map[string]any{"archived": true}), http.StatusConflict, "last_active_member")
	})

	t.Run("unknown member", func(t *testing.T) {
		for _, p := range []string{"/api/members/999", "/api/members/abc", "/api/members/0"} {
			expectError(t, do(t, h, http.MethodPatch, p, map[string]any{"name": "X"}), http.StatusNotFound, "member_not_found")
		}
	})
}

func TestListMembersInvalidFilter(t *testing.T) {
	rec := do(t, newTestHandler(t), http.MethodGet, "/api/members?archived=maybe", nil)
	expectError(t, rec, http.StatusBadRequest, "validation_failed")
}

func TestDeleteMember(t *testing.T) {
	f := newSessionFixture(t)
	path := func(id int64) string { return fmt.Sprintf("/api/members/%d", id) }
	// newArchived adds a member, lets setup give it history, then archives it.
	newArchived := func(name string, setup func(m memberJSON)) memberJSON {
		rec := do(t, f.h, http.MethodPost, "/api/members", map[string]any{"name": name})
		expect(t, rec, http.StatusCreated)
		m := decode[memberJSON](t, rec)
		setup(m)
		expect(t, do(t, f.h, http.MethodPatch, path(m.ID), map[string]any{"archived": true}), http.StatusOK)
		return m
	}

	t.Run("active members cannot be deleted", func(t *testing.T) {
		expectError(t, do(t, f.h, http.MethodDelete, path(f.ana.ID), nil), http.StatusConflict, "member_not_archived")
	})

	t.Run("archived member without history", func(t *testing.T) {
		m := newArchived("Pepe", func(memberJSON) {})
		expect(t, do(t, f.h, http.MethodDelete, path(m.ID), nil), http.StatusNoContent)
		if got := fmt.Sprint(names(listMembers(t, f.h, ""))); got != "[Ana Luis]" {
			t.Errorf("members = %s, want [Ana Luis]", got)
		}
		expectError(t, do(t, f.h, http.MethodDelete, path(m.ID), nil), http.StatusNotFound, "member_not_found")
	})

	for name, setup := range map[string]func(m memberJSON){
		"played a session": func(m memberJSON) { f.mustCreate(t, f.catan.ID, "2026-12-01", m.ID) },
		// R7: the rating outlives the session it came from.
		"rated a game": func(m memberJSON) {
			s := f.mustCreate(t, f.azul.ID, "2026-12-01", m.ID)
			rate(t, f.h, f.azul.ID, m.ID, 4)
			expect(t, do(t, f.h, http.MethodDelete, fmt.Sprintf("/api/sessions/%d", s.ID), nil), http.StatusNoContent)
		},
		"owns a game": func(m memberJSON) { createGame(t, f.h, map[string]any{"name": "Owned by " + m.Name, "owned_by": m.ID}) },
	} {
		t.Run(name, func(t *testing.T) {
			m := newArchived(name, setup)
			expectError(t, do(t, f.h, http.MethodDelete, path(m.ID), nil), http.StatusConflict, "member_has_history")
		})
	}

	t.Run("unknown member", func(t *testing.T) {
		for _, p := range []string{"/api/members/999", "/api/members/abc"} {
			expectError(t, do(t, f.h, http.MethodDelete, p, nil), http.StatusNotFound, "member_not_found")
		}
	})
}
