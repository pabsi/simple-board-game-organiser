package api

import (
	"net/http"
	"strings"
	"testing"
)

func TestAdminSettings(t *testing.T) {
	h := newTestHandler(t)

	// Writes need setup (R1); BGG is disabled by default, fetching from the other sites on.
	expectError(t, do(t, h, http.MethodPut, "/api/admin/settings", adminSettings{BGGEnabled: true}), http.StatusConflict, "setup_required")
	completeSetup(t, h, "Ana")
	rec := do(t, h, http.MethodGet, "/api/admin/settings", nil)
	expect(t, rec, http.StatusOK)
	if got := decode[adminSettings](t, rec); got != (adminSettings{ZacatrusFetchMetadata: true, BGAFetchMetadata: true, DownloadImages: true}) {
		t.Fatalf("defaults = %+v, want BGG disabled with no key, other sources and downloads on", got)
	}

	expect(t, do(t, h, http.MethodPut, "/api/admin/settings", adminSettings{BGGEnabled: true, BGGAPIKey: "  abc  ", BGAFetchMetadata: true}), http.StatusOK)
	rec = do(t, h, http.MethodGet, "/api/admin/settings", nil)
	expect(t, rec, http.StatusOK)
	if got, want := decode[adminSettings](t, rec), (adminSettings{BGGEnabled: true, BGGAPIKey: "abc", BGAFetchMetadata: true}); got != want {
		t.Fatalf("after save = %+v, want %+v", got, want)
	}

	e := expectError(t, do(t, h, http.MethodPut, "/api/admin/settings", adminSettings{BGGAPIKey: strings.Repeat("x", 201), FlareSolverrURL: "192.168.1.3:8191"}),
		http.StatusBadRequest, "validation_failed")
	if e.Fields["bgg_api_key"] != "too_long" || e.Fields["flaresolverr_url"] != "invalid_http_url" {
		t.Errorf("fields = %v, want bgg_api_key too_long and flaresolverr_url invalid_http_url", e.Fields)
	}

	want := adminSettings{FlareSolverrURL: "http://192.168.1.3:8191"}
	expect(t, do(t, h, http.MethodPut, "/api/admin/settings", adminSettings{FlareSolverrURL: " http://192.168.1.3:8191 "}), http.StatusOK)
	rec = do(t, h, http.MethodGet, "/api/admin/settings", nil)
	if got := decode[adminSettings](t, rec); got != want {
		t.Errorf("after save = %+v, want %+v", got, want)
	}
}
