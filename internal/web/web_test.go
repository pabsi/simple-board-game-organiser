package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestSPAHandler(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":           {Data: []byte("<html>index</html>")},
		"assets/app-abc123.js": {Data: []byte("console.log(1)")},
		"favicon.svg":          {Data: []byte("<svg/>")},
	}
	h := SPAHandler(fsys)

	tests := []struct {
		name         string
		path         string
		wantStatus   int
		wantBody     string
		wantCacheCtl string
	}{
		{"root serves index", "/", 200, "<html>index</html>", "no-cache"},
		{"client route falls back to index", "/games/42", 200, "<html>index</html>", "no-cache"},
		{"hashed asset is immutable", "/assets/app-abc123.js", 200, "console.log(1)", "public, max-age=31536000, immutable"},
		{"other static file", "/favicon.svg", 200, "<svg/>", ""},
		{"missing file with extension is 404", "/assets/missing.js", 404, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantBody != "" && rec.Body.String() != tt.wantBody {
				t.Errorf("body = %q, want %q", rec.Body.String(), tt.wantBody)
			}
			if got := rec.Header().Get("Cache-Control"); got != tt.wantCacheCtl {
				t.Errorf("Cache-Control = %q, want %q", got, tt.wantCacheCtl)
			}
		})
	}
}

func TestDistContainsIndex(t *testing.T) {
	fsys, err := Dist()
	if err != nil {
		t.Fatalf("Dist() error = %v", err)
	}
	if _, err := fsys.Open("index.html"); err != nil {
		t.Fatalf("embedded dist has no index.html (run `make web-build` or `make web-stub`): %v", err)
	}
}
