// Package scrape finds a game's picture by reading its page on a supported
// website: BoardGameGeek or Zacatrus, or BoardGameGeek's XML API2 when given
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

// sites maps each supported host to the function that finds the picture in its pages.
var sites = map[string]func(page string) (string, error){
	bggHost:           bggImage,
	"www." + bggHost:  bggImage,
	"zacatrus.es":     zacatrusImage,
	"www.zacatrus.es": zacatrusImage,
}

// Supported reports whether ImageURL knows the website of link.
func Supported(link string) bool {
	_, ok := siteOf(link)
	return ok
}

func siteOf(link string) (func(string) (string, error), bool) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, false
	}
	find, ok := sites[strings.ToLower(u.Hostname())]
	return find, ok
}

// ImageURL returns the picture of the game whose page is link. flareSolverrURL
// may be empty: pages behind a Cloudflare challenge then fail with ErrChallenge.
// With a bggAPIKey, BGG game pictures come from the XML API2 instead of the page.
func ImageURL(ctx context.Context, link, flareSolverrURL, bggAPIKey string) (string, error) {
	find, ok := siteOf(link)
	if !ok {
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
