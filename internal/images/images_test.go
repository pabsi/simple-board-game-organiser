package images

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func pngOf(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		for y := range h {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestIsPublic(t *testing.T) {
	for addr, want := range map[string]bool{
		"8.8.8.8":              true,
		"2606:4700::1111":      true,
		"127.0.0.1":            false,
		"10.1.2.3":             false,
		"172.16.0.1":           false,
		"192.168.1.84":         false,
		"169.254.169.254":      false, // cloud metadata
		"100.100.1.1":          false,
		"0.0.0.0":              false,
		"::1":                  false,
		"fd00::1":              false,
		"fe80::1":              false,
		"::ffff:192.168.1.1":   false,
		"64:ff9b::c0a8:101":    false,
		"2002:c0a8:101::1":     false,
		"224.0.0.1":            false,
		"255.255.255.255":      false,
		"::ffff:8.8.8.8":       true,
		"2001:4860:4860::8888": true,
	} {
		if got := isPublic(netip.MustParseAddr(addr)); got != want {
			t.Errorf("isPublic(%s) = %v, want %v", addr, got, want)
		}
	}
}

func TestDownloadRefusesPrivateAddresses(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(pngOf(t, 4, 4, color.Black))
	}))
	defer srv.Close()
	_, _, err := Download(context.Background(), srv.URL) // 127.0.0.1, through the real client
	if err == nil || !strings.Contains(err.Error(), "not a public address") {
		t.Fatalf("err = %v, want a refused connection", err)
	}
	if _, _, err := Download(context.Background(), "http://example.com/a.png"); err == nil {
		t.Fatal("plain http URL accepted")
	}
}

func TestDownload(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.UserAgent() != browserUA {
			w.WriteHeader(444)
			return
		}
		switch r.URL.Path {
		case "/ok.png":
			w.Write(pngOf(t, 1024, 256, color.White))
		case "/huge":
			w.Write(make([]byte, maxDownloadBytes+1))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	saved := client
	client = srv.Client()
	t.Cleanup(func() { client = saved })

	data, ext, err := Download(context.Background(), srv.URL+"/ok.png")
	if err != nil || ext != "jpg" {
		t.Fatalf("Download = %q, %v; want a jpg", ext, err)
	}
	if cfg, _, _ := image.DecodeConfig(bytes.NewReader(data)); cfg.Width != 512 || cfg.Height != 128 {
		t.Errorf("size = %d×%d, want 512×128", cfg.Width, cfg.Height)
	}
	for _, path := range []string{"/huge", "/missing"} {
		if _, _, err := Download(context.Background(), srv.URL+path); err == nil {
			t.Errorf("%s: no error", path)
		}
	}
}

func TestProcess(t *testing.T) {
	tests := []struct {
		name          string
		data          []byte
		wantExt       string
		wantW, wantH  int
		wantErrSubstr string
	}{
		{"tall shrinks", pngOf(t, 300, 900, color.White), "jpg", 170, 512, ""},
		{"small kept", pngOf(t, 100, 50, color.White), "jpg", 100, 50, ""},
		{"transparent stays png", pngOf(t, 600, 600, color.Transparent), "png", 512, 512, ""},
		{"svg refused", []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`), "", 0, 0, "not a supported picture"},
		{"garbage refused", []byte("hello"), "", 0, 0, "not a supported picture"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, ext, err := Process(tt.data)
			if tt.wantErrSubstr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErrSubstr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErrSubstr)
				}
				return
			}
			if err != nil || ext != tt.wantExt {
				t.Fatalf("Process = %q, %v; want %q", ext, err, tt.wantExt)
			}
			cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.Width != tt.wantW || cfg.Height != tt.wantH {
				t.Errorf("size = %d×%d (%v), want %d×%d", cfg.Width, cfg.Height, err, tt.wantW, tt.wantH)
			}
		})
	}
}

func TestStore(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	name, err := s.Save([]byte("picture"), "jpg")
	if err != nil || !ValidName(name) || !s.Exists(name) {
		t.Fatalf("Save = %q, %v", name, err)
	}
	if again, err := s.Save([]byte("picture"), "jpg"); err != nil || again != name {
		t.Errorf("second Save = %q, %v; want %q", again, err, name)
	}
	if _, err := s.Save([]byte("x"), "svg"); err == nil {
		t.Error("svg saved")
	}
	if names, err := s.Names(); err != nil || len(names) != 1 {
		t.Errorf("Names = %v, %v; want one (no temporary files left)", names, err)
	}
	if err := s.Remove("../secret.jpg"); err == nil {
		t.Error("Remove accepted a path")
	}
	if err := s.Remove(name); err != nil || s.Exists(name) {
		t.Errorf("Remove = %v, exists %v", err, s.Exists(name))
	}
	if err := s.Remove(name); err != nil {
		t.Errorf("second Remove = %v, want nil", err)
	}
}

func TestServeHTTP(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	name, err := s.Save(pngOf(t, 2, 2, color.Transparent), "png")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Dir, "notes.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /images/{name}", s)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/images/"+name, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	for header, want := range map[string]string{
		"Content-Type":            "image/png",
		"Cache-Control":           "public, max-age=31536000, immutable",
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "default-src 'none'; sandbox",
		"ETag":                    `"` + name[:64] + `"`,
	} {
		if got := rec.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/images/"+name, nil)
	req.Header.Set("If-None-Match", rec.Header().Get("ETag"))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Errorf("revalidation status = %d, want 304", rec.Code)
	}

	for _, path := range []string{"/images/notes.txt", "/images/" + strings.Repeat("0", 64) + ".jpg", "/images/..%2fapp.db"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", path, rec.Code)
		}
	}
}
