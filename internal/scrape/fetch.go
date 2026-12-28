package scrape

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ErrChallenge means the page sits behind a Cloudflare challenge and no FlareSolverr is set.
var ErrChallenge = errors.New("the website answered with a Cloudflare challenge; set a FlareSolverr URL")

const (
	// solveTimeout is how long FlareSolverr may take to solve a challenge and load the page.
	solveTimeout = 60 * time.Second
	maxPageBytes = 8 << 20
)

var client = &http.Client{Timeout: solveTimeout + 15*time.Second, CheckRedirect: checkRedirect}

// checkRedirect follows redirects only to supported sites over https (e.g. Board Game Arena's
// language subdomains), so a page cannot send the server to another host, such as one on the home network.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme != "https" || !Supported(req.URL.String()) {
		return fmt.Errorf("redirect to %s refused: not a supported site", req.URL.Redacted())
	}
	if len(via) >= 10 { // net/http's default limit
		return errors.New("stopped after 10 redirects")
	}
	return nil
}

// getPage returns the HTML at pageURL. It asks the site directly and only goes
// through FlareSolverr when Cloudflare answers with a challenge.
func getPage(ctx context.Context, pageURL, flareSolverrURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	// Cloudflare marks challenge pages with this header:
	// https://developers.cloudflare.com/cloudflare-challenges/challenge-types/challenge-pages/detect-response/
	if resp.Header.Get("Cf-Mitigated") == "challenge" {
		if flareSolverrURL == "" {
			return "", ErrChallenge
		}
		return getViaFlareSolverr(ctx, pageURL, flareSolverrURL)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s returned HTTP %d", pageURL, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPageBytes))
	return string(body), err
}

func getViaFlareSolverr(ctx context.Context, pageURL, flareSolverrURL string) (string, error) {
	body, err := json.Marshal(map[string]any{"cmd": "request.get", "url": pageURL, "maxTimeout": solveTimeout.Milliseconds()})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(flareSolverrURL, "/")+"/v1", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("flaresolverr: %w", err)
	}
	defer resp.Body.Close()

	var out struct {
		Status   string `json:"status"`
		Message  string `json:"message"`
		Solution struct {
			Status   int    `json:"status"`
			Response string `json:"response"`
		} `json:"solution"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2*maxPageBytes)).Decode(&out); err != nil {
		return "", fmt.Errorf("flaresolverr: HTTP %d, unreadable reply: %w", resp.StatusCode, err)
	}
	if out.Status != "ok" {
		return "", fmt.Errorf("flaresolverr: %s: %s", out.Status, out.Message)
	}
	if out.Solution.Status != http.StatusOK {
		return "", fmt.Errorf("%s returned HTTP %d (via flaresolverr)", pageURL, out.Solution.Status)
	}
	return out.Solution.Response, nil
}
