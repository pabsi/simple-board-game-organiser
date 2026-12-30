package api

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pabsi/simple-board-game-organiser/internal/db/sqlc"
	"github.com/pabsi/simple-board-game-organiser/internal/scrape"
)

const (
	settingBGGEnabled = "bgg_enabled"
	settingBGGAPIKey  = "bgg_api_key"
	// Overrides the FLARESOLVERR_URL env var when set.
	settingFlareSolverrURL = "flaresolverr_url"
	maxBGGAPIKeyLen        = 200
	maxFlareSolverrURLLen  = 200
)

// fetchMetadataSetting is the key of a source's "Fetch metadata if possible" switch: on unless stored "false".
func fetchMetadataSetting(source string) string { return "fetch_metadata_" + source }

type adminSettings struct {
	BGGEnabled      bool   `json:"bgg_enabled"`
	BGGAPIKey       string `json:"bgg_api_key"`
	FlareSolverrURL string `json:"flaresolverr_url"`
	// "Fetch metadata if possible" per website; BGG has none, as it always wins.
	ZacatrusFetchMetadata bool `json:"zacatrus_fetch_metadata"`
	BGAFetchMetadata      bool `json:"bga_fetch_metadata"`
	// Download game pictures and serve them from here; off shows the external URLs.
	DownloadImages bool `json:"download_images"`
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
	zacatrus, err := s.fetchMetadataOn(r.Context(), scrape.SourceZacatrus)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	bga, err := s.fetchMetadataOn(r.Context(), scrape.SourceBGA)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	download, err := s.downloadImagesOn(r.Context())
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, adminSettings{
		BGGEnabled: enabled == "true", BGGAPIKey: key, FlareSolverrURL: fs,
		ZacatrusFetchMetadata: zacatrus, BGAFetchMetadata: bga, DownloadImages: download,
	})
}

// putAdminSettings replaces all admin settings. The key is kept when BGG is disabled.
// Turning picture downloads off deletes the downloaded copies: games show their external pictures.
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
	err := s.inTx(r.Context(), func(q *sqlc.Queries) error {
		for key, value := range map[string]string{
			settingBGGEnabled:                           strconv.FormatBool(req.BGGEnabled),
			settingBGGAPIKey:                            req.BGGAPIKey,
			settingFlareSolverrURL:                      req.FlareSolverrURL,
			fetchMetadataSetting(scrape.SourceZacatrus): strconv.FormatBool(req.ZacatrusFetchMetadata),
			fetchMetadataSetting(scrape.SourceBGA):      strconv.FormatBool(req.BGAFetchMetadata),
			settingDownloadImages:                       strconv.FormatBool(req.DownloadImages),
		} {
			if err := q.SetSetting(r.Context(), sqlc.SetSettingParams{Key: key, Value: value}); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil && !req.DownloadImages {
		err = s.dropAllImageFiles(r.Context())
	}
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, req)
}
