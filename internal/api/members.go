package api

import (
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/pabsi/simple-board-game-organiser/internal/db/sqlc"
)

const maxNameLen = 50

var colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type memberJSON struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	Color        *string `json:"color"`
	CreatedAt    string  `json:"created_at"`
	ArchivedAt   *string `json:"archived_at"`
	FamilyMember bool    `json:"family_member"`
}

func toMemberJSON(m sqlc.Member) memberJSON {
	return memberJSON{
		ID:           m.ID,
		Name:         m.Name,
		Color:        stringPtr(m.Color),
		CreatedAt:    m.CreatedAt,
		ArchivedAt:   stringPtr(m.ArchivedAt),
		FamilyMember: m.FamilyMember == 1,
	}
}

// memberInput is the body of POST /api/members and each entry of POST /api/setup.
type memberInput struct {
	Name         string  `json:"name"`
	Color        *string `json:"color"`
	FamilyMember bool    `json:"family_member"`
}

// validate normalises the input in place and records field errors under prefix.
func (m *memberInput) validate(prefix string, fields map[string]string) {
	m.Name = strings.TrimSpace(m.Name)
	if code := validateName(m.Name); code != "" {
		fields[prefix+"name"] = code
	}
	if m.Color != nil && *m.Color == "" {
		m.Color = nil
	}
	if m.Color != nil {
		if !colorRe.MatchString(*m.Color) {
			fields[prefix+"color"] = "invalid"
		} else {
			c := strings.ToLower(*m.Color)
			m.Color = &c
		}
	}
}

func validateName(name string) string {
	switch {
	case name == "":
		return "required"
	case utf8.RuneCountInString(name) > maxNameLen:
		return "too_long"
	}
	return ""
}

// foldName returns the key used to compare names case-insensitively,
// matching the database's COLLATE NOCASE closely enough for ASCII names.
func foldName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// listMembers returns all members ordered by name. ?archived=true returns only
// archived members, ?archived=false only active ones.
func (s *server) listMembers(w http.ResponseWriter, r *http.Request) {
	filter := r.URL.Query().Get("archived")
	if filter != "" && filter != "true" && filter != "false" {
		writeValidation(w, map[string]string{"archived": "invalid"})
		return
	}
	rows, err := s.q.ListMembers(r.Context())
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	out := make([]memberJSON, 0, len(rows))
	for _, m := range rows {
		if filter == "true" && !m.ArchivedAt.Valid || filter == "false" && m.ArchivedAt.Valid {
			continue
		}
		out = append(out, toMemberJSON(m))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) createMember(w http.ResponseWriter, r *http.Request) {
	var in memberInput
	if !decodeJSON(w, r, &in) {
		return
	}
	fields := map[string]string{}
	in.validate("", fields)
	if len(fields) > 0 {
		writeValidation(w, fields)
		return
	}

	row, err := s.q.CreateMember(r.Context(), sqlc.CreateMemberParams{Name: in.Name, Color: nullString(in.Color), FamilyMember: boolInt(in.FamilyMember)})
	switch {
	case isUniqueViolation(err):
		writeError(w, http.StatusConflict, "member_name_taken", "a member with that name already exists")
	case err != nil:
		writeInternal(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, toMemberJSON(row))
	}
}

// memberPatch is the body of PATCH /api/members/{id}. Absent fields are left unchanged.
type memberPatch struct {
	Name         *string          `json:"name"`
	Color        optional[string] `json:"color"`
	Archived     *bool            `json:"archived"`
	FamilyMember *bool            `json:"family_member"`
}

var errLastActiveMember = errors.New("cannot archive the last active member")

// updateMember renames, recolours, archives or unarchives a member (R2), or moves it in or out of the family.
// Archiving the last active member is rejected so sessions can still be logged.
func (s *server) updateMember(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "member_not_found", "member not found")
		return
	}
	var p memberPatch
	if !decodeJSON(w, r, &p) {
		return
	}

	fields := map[string]string{}
	if p.Name != nil {
		*p.Name = strings.TrimSpace(*p.Name)
		if code := validateName(*p.Name); code != "" {
			fields["name"] = code
		}
	}
	if p.Color.Set && !p.Color.Null {
		if p.Color.Value == "" {
			p.Color.Null = true
		} else if !colorRe.MatchString(p.Color.Value) {
			fields["color"] = "invalid"
		}
	}
	if len(fields) > 0 {
		writeValidation(w, fields)
		return
	}

	var updated sqlc.Member
	err := s.inTx(r.Context(), func(q *sqlc.Queries) error {
		m, err := q.GetMember(r.Context(), id)
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}

		params := sqlc.UpdateMemberParams{ID: id, Name: m.Name, Color: m.Color, ArchivedAt: m.ArchivedAt, FamilyMember: m.FamilyMember}
		if p.FamilyMember != nil {
			params.FamilyMember = boolInt(*p.FamilyMember)
		}
		if p.Name != nil {
			params.Name = *p.Name
		}
		if p.Color.Set {
			params.Color = sql.NullString{}
			if !p.Color.Null {
				params.Color = sql.NullString{String: strings.ToLower(p.Color.Value), Valid: true}
			}
		}
		if p.Archived != nil {
			switch {
			case *p.Archived && !m.ArchivedAt.Valid:
				active, err := q.CountActiveMembers(r.Context())
				if err != nil {
					return err
				}
				if active <= 1 {
					return errLastActiveMember
				}
				params.ArchivedAt = sql.NullString{String: now(), Valid: true}
			case !*p.Archived:
				params.ArchivedAt = sql.NullString{}
			}
		}

		updated, err = q.UpdateMember(r.Context(), params)
		return err
	})
	switch {
	case errors.Is(err, errNotFound):
		writeError(w, http.StatusNotFound, "member_not_found", "member not found")
	case errors.Is(err, errLastActiveMember):
		writeError(w, http.StatusConflict, "last_active_member", "cannot archive the last active member")
	case isUniqueViolation(err):
		writeError(w, http.StatusConflict, "member_name_taken", "a member with that name already exists")
	case err != nil:
		writeInternal(w, r, err)
	default:
		writeJSON(w, http.StatusOK, toMemberJSON(updated))
	}
}

var errMemberNotArchived = errors.New("member is not archived")

// deleteMember deletes an archived member with no history (R2). The foreign keys
// (ON DELETE RESTRICT) do the history check: SQLite refuses the delete while the
// member is in a session, has a rating or owns a game.
func (s *server) deleteMember(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "member_not_found", "member not found")
		return
	}
	err := s.inTx(r.Context(), func(q *sqlc.Queries) error {
		m, err := q.GetMember(r.Context(), id)
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if !m.ArchivedAt.Valid {
			return errMemberNotArchived
		}
		return q.DeleteMember(r.Context(), id)
	})
	switch {
	case errors.Is(err, errNotFound):
		writeError(w, http.StatusNotFound, "member_not_found", "member not found")
	case errors.Is(err, errMemberNotArchived):
		writeError(w, http.StatusConflict, "member_not_archived", "only archived members can be deleted")
	case isForeignKeyViolation(err):
		writeError(w, http.StatusConflict, "member_has_history", "members with sessions, ratings or owned games cannot be deleted")
	case err != nil:
		writeInternal(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
