package scrape

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
)

var (
	// Game pages: the game's own picture, in the preloaded item JSON (the header image, about 246×300).
	bggItemImageRe = regexp.MustCompile(`"imageurl":("(?:[^"\\]|\\.)*")`)
	// Older pages (e.g. /boardgameversion/): the item's picture (200×150).
	bggImageSrcRe = regexp.MustCompile(`<link rel="image_src" href="([^"]+)"`)
	// Last resort: the Open Graph picture (1200×630).
	bggOGImageRe = regexp.MustCompile(`<meta property="og:image" content="([^"]+)"`)
)

// bggGenericImage is BGG's logo, the og:image of pages without a picture of their own.
const bggGenericImage = "https://cf.geekdo-static.com/images/opengraph/bgg_opengraph.png"

// bggImage extracts the game's picture URL from a BoardGameGeek page.
func bggImage(page string) (string, error) {
	var found string
	if m := bggItemImageRe.FindStringSubmatch(page); m != nil {
		if err := json.Unmarshal([]byte(m[1]), &found); err != nil {
			return "", fmt.Errorf("decode imageurl: %w", err)
		}
	} else if m := bggImageSrcRe.FindStringSubmatch(page); m != nil {
		found = html.UnescapeString(m[1])
	} else if m := bggOGImageRe.FindStringSubmatch(page); m != nil {
		found = html.UnescapeString(m[1])
	}
	if found == "" || found == bggGenericImage {
		return "", errNoImage
	}
	return found, nil
}
