// Package scrape finds a game's picture by reading its page on a supported
// website: BoardGameGeek, Zacatrus or Board Game Arena, or BoardGameGeek's XML API2 when given
// an API key. Pages behind a Cloudflare challenge are
// read through FlareSolverr (https://github.com/FlareSolverr/FlareSolverr).
package scrape

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// ErrUnsupportedSite means no scraper knows the link's website.
var ErrUnsupportedSite = errors.New("unsupported website")

const bggHost = "boardgamegeek.com"

// The websites pictures can be fetched from, as Source names them.
const (
	SourceBGG      = "bgg"
	SourceZacatrus = "zacatrus"
	SourceBGA      = "bga"
)

// finders maps each source to the function that finds the picture in its pages.
var finders = map[string]func(page string) (string, error){
	SourceBGG:      bggImage,
	SourceZacatrus: zacatrusImage,
	SourceBGA:      bgaImage,
}

// Source returns which supported website link is on, or "" if none.
func Source(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	switch host := strings.ToLower(u.Hostname()); {
	case host == bggHost || host == "www."+bggHost:
		return SourceBGG
	case host == "zacatrus.es" || host == "www.zacatrus.es":
		return SourceZacatrus
	case isBGAHost(host):
		return SourceBGA
	}
	return ""
}

// Supported reports whether ImageURL knows the website of link.
func Supported(link string) bool { return Source(link) != "" }

// ImageURL returns the picture of the game whose page is link. flareSolverrURL
// may be empty: pages behind a Cloudflare challenge then fail with ErrChallenge.
// With a bggAPIKey, BGG game pictures come from the XML API2 instead of the page.
func ImageURL(ctx context.Context, link, flareSolverrURL, bggAPIKey string) (string, error) {
	find := finders[Source(link)]
	if find == nil {
		return "", ErrUnsupportedSite
	}
	var image string
	var err error
	if id := bggThingID(link); id != "" && bggAPIKey != "" {
		image, err = bggAPIImage(ctx, id, bggAPIKey)
	} else {
		var page string
		if page, err = getPage(ctx, link, flareSolverrURL); err == nil {
			image, err = find(page)
		}
	}
	if err != nil {
		return "", err
	}
	// Pages are untrusted: only keep an https URL.
	if u, err := url.Parse(image); err != nil || u.Scheme != "https" || u.Host == "" {
		return "", fmt.Errorf("image URL %q is not https", image)
	}
	return image, nil
}

var errNoImage = errors.New("no image on the page")
