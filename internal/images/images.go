// Package images downloads game pictures, shrinks and re-encodes them, and
// stores and serves them under the SHA-256 of their content, so a file never
// changes and browsers may cache it for a year.
package images

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // decoders: only these four formats are accepted (no SVG, which can carry scripts)
	"image/jpeg"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	// MaxSide is the longest side of a stored picture, in pixels.
	MaxSide          = 512
	maxDownloadBytes = 10 << 20
	// maxPixels refuses pictures that would take too much memory to decode ("decompression bombs").
	maxPixels       = 25_000_000 // about 100 MB decoded; BGG's largest covers are under 10
	downloadTimeout = 20 * time.Second
)

// nameRE matches the only file names Store writes and serves, so a name can never leave the directory.
var nameRE = regexp.MustCompile(`^[0-9a-f]{64}\.(jpg|png)$`)

// ValidName reports whether name is a stored picture's file name.
func ValidName(name string) bool { return nameRE.MatchString(name) }

// Verify reports whether data may be stored as name, e.g. from a backup: name is
// the SHA-256 of data, and data is a picture of the type its extension says.
func Verify(name string, data []byte) error {
	if !ValidName(name) {
		return fmt.Errorf("invalid picture name %q", name)
	}
	sum := sha256.Sum256(data)
	hash, ext, _ := strings.Cut(name, ".")
	if hash != hex.EncodeToString(sum[:]) {
		return fmt.Errorf("%s: content does not match its name", name)
	}
	want := map[string]string{"jpg": "jpeg", "png": "png"}[ext]
	if _, format, err := image.DecodeConfig(bytes.NewReader(data)); err != nil || format != want {
		return fmt.Errorf("%s: not a %s picture", name, want)
	}
	return nil
}

// blocked are address ranges that are not on the public internet, or that can lead back to
// private ones (NAT64 and 6to4 embed an IPv4 address), beyond what netip's methods cover.
var blocked = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT, also used by Tailscale
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"),
}

// isPublic reports whether a is a public internet address.
func isPublic(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() {
		return false
	}
	for _, p := range blocked {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// publicOnly runs for every connection, after DNS resolution: a name that resolves to a private
// address (including by DNS rebinding) is refused, so a picture URL cannot reach the home network.
func publicOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	if !isPublic(a) {
		return fmt.Errorf("refused to connect to %s: not a public address", a)
	}
	return nil
}

// client is replaced in tests, whose servers listen on loopback addresses.
var client = &http.Client{
	Timeout: downloadTimeout,
	Transport: &http.Transport{
		Proxy:               nil, // a proxy would make the connection, out of publicOnly's sight
		DialContext:         (&net.Dialer{Timeout: 10 * time.Second, Control: publicOnly}).DialContext,
		TLSHandshakeTimeout: 10 * time.Second,
	},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return fmt.Errorf("redirect to %s refused: not https", req.URL.Redacted())
		}
		if len(via) >= 5 {
			return errors.New("stopped after 5 redirects")
		}
		return nil
	},
}

// browserUA is sent because some shops (nginx answering 444) refuse non-browser clients.
const browserUA = "Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0"

// Download fetches the https picture at url from a public address and returns it
// re-encoded (see Process).
func Download(ctx context.Context, url string) (data []byte, ext string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", err
	}
	if req.URL.Scheme != "https" {
		return nil, "", errors.New("not an https URL")
	}
	req.Header.Set("User-Agent", browserUA) // Go keeps it on redirects
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDownloadBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(body) > maxDownloadBytes {
		return nil, "", fmt.Errorf("larger than %d MB", maxDownloadBytes>>20)
	}
	return Process(body)
}

// Process decodes a JPEG, PNG, GIF (first frame) or WebP picture, recognised by its
// content, shrinks it to at most MaxSide pixels on its longer side, keeping its
// proportions, and re-encodes it: JPEG when opaque, else PNG. Re-encoding also drops
// anything else the file carried, such as metadata or hidden payloads.
func Process(data []byte) ([]byte, string, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("not a supported picture: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxPixels {
		return nil, "", fmt.Errorf("picture too large: %d×%d", cfg.Width, cfg.Height)
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("not a supported picture: %w", err)
	}
	w, h := fit(src.Bounds().Dx(), src.Bounds().Dy())
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)

	var buf bytes.Buffer
	if dst.Opaque() {
		err = jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 85})
		return buf.Bytes(), "jpg", err
	}
	err = png.Encode(&buf, dst)
	return buf.Bytes(), "png", err
}

// fit returns w×h shrunk to at most MaxSide on the longer side, keeping the
// proportions; smaller pictures are not enlarged.
func fit(w, h int) (int, int) {
	long := max(w, h)
	if long <= MaxSide {
		return w, h
	}
	return max(1, w*MaxSide/long), max(1, h*MaxSide/long)
}

// Store keeps pictures in Dir, each named after the SHA-256 of its content.
type Store struct{ Dir string }

// Save writes data as "<sha256>.<ext>" and returns that name. A file with the
// same name already holds the same content, so it is kept.
func (s Store) Save(data []byte, ext string) (string, error) {
	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:]) + "." + ext
	if !ValidName(name) {
		return "", fmt.Errorf("invalid picture type %q", ext)
	}
	path := filepath.Join(s.Dir, name)
	if _, err := os.Stat(path); err == nil {
		return name, nil
	}
	// Written aside, then renamed: a reader never sees a half-written file.
	tmp, err := os.CreateTemp(s.Dir, ".tmp-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name()) // fails harmlessly once renamed
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return "", err
	}
	return name, os.Rename(tmp.Name(), path)
}

// Exists reports whether the picture name is stored.
func (s Store) Exists(name string) bool {
	_, err := os.Stat(filepath.Join(s.Dir, name))
	return ValidName(name) && err == nil
}

// Remove deletes the picture name; one already gone is not an error.
func (s Store) Remove(name string) error {
	if !ValidName(name) {
		return fmt.Errorf("invalid picture name %q", name)
	}
	if err := os.Remove(filepath.Join(s.Dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Names lists the stored pictures.
func (s Store) Names() ([]string, error) {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if ValidName(e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// ServeHTTP serves GET /images/{name}. A name is its content's hash, so the file
// never changes: browsers keep it for a year without asking again.
func (s Store) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !ValidName(name) {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(filepath.Join(s.Dir, name))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", map[string]string{".jpg": "image/jpeg", ".png": "image/png"}[filepath.Ext(name)])
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	h.Set("ETag", `"`+name[:64]+`"`) // ServeContent answers If-None-Match with 304
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	http.ServeContent(w, r, name, info.ModTime(), f)
}
