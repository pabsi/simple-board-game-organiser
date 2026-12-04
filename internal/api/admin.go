package api

import (
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/pabsi/simple-board-game-organiser/internal/db/sqlc"
)

const (
	settingBGGEnabled = "bgg_enabled"
	settingBGGAPIKey  = "bgg_api_key"
	// Overrides the FLARESOLVERR_URL env var when set.
	settingFlareSolverrURL = "flaresolverr_url"
	maxBGGAPIKeyLen        = 200
	maxFlareSolverrURLLen  = 200
)

type adminSettings struct {
	BGGEnabled      bool   `json:"bgg_enabled"`
	BGGAPIKey       string `json:"bgg_api_key"`
	FlareSolverrURL string `json:"flaresolverr_url"`
}

func (s *server) getAdminSettings(w http.ResponseWriter, r *http.Request) {
	enabled, err := getSetting(r.Context(), s.q, settingBGGEnabled)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	key, err := getSetting(r.Context(), s.q, settingBGGAPIKey)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	fs, err := getSetting(r.Context(), s.q, settingFlareSolverrURL)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, adminSettings{BGGEnabled: enabled == "true", BGGAPIKey: key, FlareSolverrURL: fs})
}

// putAdminSettings replaces all admin settings. The key is kept when BGG is disabled.
func (s *server) putAdminSettings(w http.ResponseWriter, r *http.Request) {
	var req adminSettings
	if !decodeJSON(w, r, &req) {
		return
	}
	req.BGGAPIKey = strings.TrimSpace(req.BGGAPIKey)
	req.FlareSolverrURL = strings.TrimSpace(req.FlareSolverrURL)
	fields := map[string]string{}
	if utf8.RuneCountInString(req.BGGAPIKey) > maxBGGAPIKeyLen {
		fields["bgg_api_key"] = "too_long"
	}
	if utf8.RuneCountInString(req.FlareSolverrURL) > maxFlareSolverrURLLen {
		fields["flaresolverr_url"] = "too_long"
	} else if u, err := url.Parse(req.FlareSolverrURL); req.FlareSolverrURL != "" &&
		(err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "") {
		fields["flaresolverr_url"] = "invalid_http_url"
	}
	if len(fields) > 0 {
		writeValidation(w, fields)
		return
	}
	enabled := "false"
	if req.BGGEnabled {
		enabled = "true"
	}
	err := s.inTx(r.Context(), func(q *sqlc.Queries) error {
		if err := q.SetSetting(r.Context(), sqlc.SetSettingParams{Key: settingBGGEnabled, Value: enabled}); err != nil {
			return err
		}
		if err := q.SetSetting(r.Context(), sqlc.SetSettingParams{Key: settingBGGAPIKey, Value: req.BGGAPIKey}); err != nil {
			return err
		}
		return q.SetSetting(r.Context(), sqlc.SetSettingParams{Key: settingFlareSolverrURL, Value: req.FlareSolverrURL})
	})
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, req)
}
