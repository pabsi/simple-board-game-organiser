package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/pabsi/simple-board-game-organiser/internal/db/sqlc"
)

const settingSetupCompleted = "setup_completed"

// getSetting returns a setting's value, or "" if it has never been set.
func getSetting(ctx context.Context, q *sqlc.Queries, key string) (string, error) {
	v, err := q.GetSetting(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// setupCompleted reports whether the setup wizard has finished (R1).
func setupCompleted(r *http.Request, q *sqlc.Queries) (bool, error) {
	v, err := getSetting(r.Context(), q, settingSetupCompleted)
	return v == "true", err
}

// requireSetup rejects requests with 409 setup_required until setup is complete (R1).
func (s *server) requireSetup(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		done, err := setupCompleted(r, s.q)
		if err != nil {
			writeInternal(w, r, err)
			return
		}
		if !done {
			writeError(w, http.StatusConflict, "setup_required", "complete the setup first")
			return
		}
		next(w, r)
	})
}

func (s *server) setupStatus(w http.ResponseWriter, r *http.Request) {
	done, err := setupCompleted(r, s.q)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"completed": done, "admin_password_from_env": s.envPasswordHash != ""})
}

type setupRequest struct {
	Members []memberInput `json:"members"`
	// AdminPassword is required unless ADMIN_PASSWORD is set, and then ignored.
	AdminPassword string `json:"admin_password"`
}

type setupResponse struct {
	Completed bool         `json:"completed"`
	Members   []memberJSON `json:"members"`
}

var errSetupDone = errors.New("setup already completed")

// completeSetup creates the initial members and marks setup as complete, in
// one transaction (R1).
func (s *server) completeSetup(w http.ResponseWriter, r *http.Request) {
	var req setupRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	fields := map[string]string{}
	if len(req.Members) == 0 {
		fields["members"] = "required"
	}
	seen := map[string]bool{}
	for i := range req.Members {
		prefix := fmt.Sprintf("members.%d.", i)
		req.Members[i].validate(prefix, fields)
		key := foldName(req.Members[i].Name)
		if key != "" && seen[key] {
			fields[prefix+"name"] = "duplicate"
		}
		seen[key] = true
	}
	var passwordHash string
	if s.envPasswordHash == "" {
		if code := validatePassword(req.AdminPassword); code != "" {
			fields["admin_password"] = code
		}
	}
	if len(fields) > 0 {
		writeValidation(w, fields)
		return
	}
	if s.envPasswordHash == "" {
		var err error
		if passwordHash, err = hashPassword(req.AdminPassword); err != nil {
			writeInternal(w, r, err)
			return
		}
	}

	var created []memberJSON
	err := s.inTx(r.Context(), func(q *sqlc.Queries) error {
		done, err := setupCompleted(r, q)
		if err != nil {
			return err
		}
		if done {
			return errSetupDone
		}
		for _, m := range req.Members {
			row, err := q.CreateMember(r.Context(), sqlc.CreateMemberParams{Name: m.Name, Color: nullString(m.Color), FamilyMember: boolInt(m.FamilyMember)})
			if err != nil {
				return err
			}
			created = append(created, toMemberJSON(row))
		}
		if passwordHash != "" {
			if err := q.SetSetting(r.Context(), sqlc.SetSettingParams{Key: settingAdminPasswordHash, Value: passwordHash}); err != nil {
				return err
			}
		}
		return q.SetSetting(r.Context(), sqlc.SetSettingParams{Key: settingSetupCompleted, Value: "true"})
	})
	switch {
	case errors.Is(err, errSetupDone):
		writeError(w, http.StatusConflict, "setup_already_completed", "setup has already been completed")
	case isUniqueViolation(err):
		writeError(w, http.StatusConflict, "member_name_taken", "a member with that name already exists")
	case err != nil:
		writeInternal(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, setupResponse{Completed: true, Members: created})
	}
}
