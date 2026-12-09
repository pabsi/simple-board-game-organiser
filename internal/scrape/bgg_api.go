package scrape

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// bggAPIBase is the XML API2, without www (it may interfere with authorization); replaced in tests.
// shortcut: a package-level test hook, so tests that swap it must not call t.Parallel().
var bggAPIBase = "https://boardgamegeek.com/xmlapi2"

// bggThingRe matches the thing id in a game page path, e.g. /boardgame/13/catan.
var bggThingRe = regexp.MustCompile(`^/(?:boardgame|boardgameexpansion|boardgameaccessory)/(\d+)(?:/|$)`)

// bggThingID returns the BGG thing id of link, or "" when link is not a BGG thing page (e.g. /boardgameversion/).
func bggThingID(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	if strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") != bggHost {
		return ""
	}
	if m := bggThingRe.FindStringSubmatch(u.Path); m != nil {
		return m[1]
	}
	return ""
}

// IsBGGThing reports whether link is a BGG game, expansion or accessory page, whose picture comes from the API given a key.
func IsBGGThing(link string) bool { return bggThingID(link) != "" }

// bggAPIImage asks the XML API2 for the picture of thing id. The token goes in a
// bearer header, as bgg-ts-client sends it (dist/esm/fetcher/concrete/TextFetcher.js).
func bggAPIImage(ctx context.Context, id, apiKey string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, bggAPIBase+"/thing?id="+id, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("BGG API returned HTTP %d", resp.StatusCode)
	}
	var out struct {
		Items []struct {
			Image string `xml:"image"`
		} `xml:"item"`
	}
	if err := xml.NewDecoder(io.LimitReader(resp.Body, maxPageBytes)).Decode(&out); err != nil {
		return "", fmt.Errorf("decode BGG API reply: %w", err)
	}
	if len(out.Items) == 0 || strings.TrimSpace(out.Items[0].Image) == "" {
		return "", errNoImage
	}
	return strings.TrimSpace(out.Items[0].Image), nil
}
