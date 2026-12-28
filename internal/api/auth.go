package api

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pabsi/simple-board-game-organiser/internal/db/sqlc"
)

const (
	settingAdminPasswordHash = "admin_password_hash"
	adminCookie              = "admin_session"
	adminSessionTTL          = 24 * time.Hour
	maxPasswordLen           = 200
)

// pbkdf2Iterations is OWASP's recommendation for PBKDF2-HMAC-SHA256. A var so tests can lower it.
var pbkdf2Iterations = 600_000

// hashPassword returns "pbkdf2-sha256$<iterations>$<salt hex>$<key hex>".
func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	rand.Read(salt) // never fails (crypto/rand docs)
	key, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iterations, 32)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2-sha256$%d$%x$%x", pbkdf2Iterations, salt, key), nil
}

func checkPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err1 := strconv.Atoi(parts[1])
	salt, err2 := hex.DecodeString(parts[2])
	want, err3 := hex.DecodeString(parts[3])
	if err1 != nil || err2 != nil || err3 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iter, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

func validatePassword(p string) string {
	switch {
	case p == "":
		return "required"
	case utf8.RuneCountInString(p) > maxPasswordLen:
		return "too_long"
	}
	return ""
}

// adminHash returns the admin password hash: ADMIN_PASSWORD's when set, else the stored one ("" if none).
func (s *server) adminHash(r *http.Request, q *sqlc.Queries) (hash string, fromEnv bool, err error) {
	if s.envPasswordHash != "" {
		return s.envPasswordHash, true, nil
	}
	hash, err = getSetting(r.Context(), q, settingAdminPasswordHash)
	return hash, false, err
}

// The session cookie is "<issued unix>.<HMAC of it keyed by the password hash>":
// no server state, and a new password ends every session.
func sessionMAC(hash string, issued string) string {
	m := hmac.New(sha256.New, []byte(hash))
	m.Write([]byte(issued))
	return hex.EncodeToString(m.Sum(nil))
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, hash string) {
	issued := strconv.FormatInt(time.Now().Unix(), 10)
	http.SetCookie(w, &http.Cookie{
		Name:     adminCookie,
		Value:    issued + "." + sessionMAC(hash, issued),
		Path:     "/api/",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteStrictMode, // also the CSRF defence
	})
}

func loggedIn(r *http.Request, hash string) bool {
	c, err := r.Cookie(adminCookie)
	if err != nil || hash == "" {
		return false
	}
	issued, mac, ok := strings.Cut(c.Value, ".")
	if !ok {
		return false
	}
	t, err := strconv.ParseInt(issued, 10, 64)
	if err != nil {
		return false
	}
	age := time.Since(time.Unix(t, 0))
	return age >= -time.Minute && age < adminSessionTTL && hmac.Equal([]byte(mac), []byte(sessionMAC(hash, issued)))
}

// requireAdmin lets a request through only with a valid admin session.
func (s *server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hash, _, err := s.adminHash(r, s.q)
		switch {
		case err != nil:
			writeInternal(w, r, err)
		case hash == "":
			writeError(w, http.StatusForbidden, "admin_password_not_set", "set an admin password first")
		case !loggedIn(r, hash):
			writeError(w, http.StatusUnauthorized, "admin_login_required", "log in as admin first")
		default:
			next(w, r)
		}
	}
}

func (s *server) adminStatus(w http.ResponseWriter, r *http.Request) {
	hash, fromEnv, err := s.adminHash(r, s.q)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"password_set": hash != "", "from_env": fromEnv, "logged_in": loggedIn(r, hash)})
}

func (s *server) adminLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	hash, _, err := s.adminHash(r, s.q)
	switch {
	case err != nil:
		writeInternal(w, r, err)
	case hash == "":
		writeError(w, http.StatusForbidden, "admin_password_not_set", "set an admin password first")
	case !checkPassword(hash, req.Password):
		writeError(w, http.StatusUnauthorized, "wrong_password", "wrong password")
	default:
		setSessionCookie(w, r, hash)
		w.WriteHeader(http.StatusNoContent)
	}
}

// adminLogout deletes this browser's session cookie.
// The cookie is stateless, so a copy of it stays valid until it expires or the password changes.
func (s *server) adminLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: adminCookie, Path: "/api/", MaxAge: -1, HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}

var (
	errPasswordFromEnv = errors.New("password set by ADMIN_PASSWORD")
	errLoginRequired   = errors.New("admin login required")
	errWrongPassword   = errors.New("wrong password")
)

// changeAdminPassword sets the stored password. The first one needs nothing
// else; after that, a session and the current password are both required.
func (s *server) changeAdminPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if code := validatePassword(req.NewPassword); code != "" {
		writeValidation(w, map[string]string{"new_password": code})
		return
	}
	newHash, err := hashPassword(req.NewPassword)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	err = s.inTx(r.Context(), func(q *sqlc.Queries) error {
		hash, fromEnv, err := s.adminHash(r, q)
		switch {
		case err != nil:
			return err
		case fromEnv:
			return errPasswordFromEnv
		case hash != "" && !loggedIn(r, hash):
			return errLoginRequired
		case hash != "" && !checkPassword(hash, req.CurrentPassword):
			return errWrongPassword
		}
		return q.SetSetting(r.Context(), sqlc.SetSettingParams{Key: settingAdminPasswordHash, Value: newHash})
	})
	switch {
	case errors.Is(err, errPasswordFromEnv):
		writeError(w, http.StatusConflict, "password_from_env", "the admin password is set by ADMIN_PASSWORD")
	case errors.Is(err, errLoginRequired):
		writeError(w, http.StatusUnauthorized, "admin_login_required", "log in as admin first")
	case errors.Is(err, errWrongPassword):
		writeValidation(w, map[string]string{"current_password": "wrong_password"})
	case err != nil:
		writeInternal(w, r, err)
	default:
		setSessionCookie(w, r, newHash) // this browser stays logged in; the others are logged out
		w.WriteHeader(http.StatusNoContent)
	}
}
