package scrape

import (
	"encoding/json"
	"fmt"
	"regexp"
)

// The product gallery (Magento) lists each picture as {"thumb", "img", "full", …, "isMain"};
// "img" is 700×700.
var zacatrusMainImageRe = regexp.MustCompile(`"img":("(?:[^"\\]|\\.)*")[^{}]*"isMain":true`)

// zacatrusImage extracts the product's main picture URL from a Zacatrus page.
func zacatrusImage(page string) (string, error) {
	m := zacatrusMainImageRe.FindStringSubmatch(page)
	if m == nil {
		return "", errNoImage
	}
	var found string
	if err := json.Unmarshal([]byte(m[1]), &found); err != nil {
		return "", fmt.Errorf("decode img: %w", err)
	}
	return found, nil
}
