package scrape

import (
	"html"
	"regexp"
	"strings"
)

const bgaHost = "boardgamearena.com"

// Game panels (/gamepanel?game=…) show the box art (280×280) as their Open Graph picture.
// Other pages show the site's banner there, so only pictures under /data/gamemedia/ count.
var bgaOGImageRe = regexp.MustCompile(`<meta property="og:image" content="(https://x\.boardgamearena\.net/data/gamemedia/[^"]+)"`)

// isBGAHost reports whether host is Board Game Arena: the bare domain redirects to
// a language subdomain (en., es., …), so links copied from the browser carry one.
func isBGAHost(host string) bool {
	return host == bgaHost || strings.HasSuffix(host, "."+bgaHost)
}

// bgaImage extracts the game's box picture URL from a Board Game Arena game panel.
func bgaImage(page string) (string, error) {
	m := bgaOGImageRe.FindStringSubmatch(page)
	if m == nil {
		return "", errNoImage
	}
	return html.UnescapeString(m[1]), nil
}
