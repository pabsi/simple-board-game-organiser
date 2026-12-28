package scrape

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

const itemImage = "https://cf.geekdo-images.com/a__itemrep/img/x=/fit-in/246x300/pic1.jpg"

func TestBGGImage(t *testing.T) {
	tests := []struct {
		name, page, want string
		wantErr          bool
	}{
		{name: "item json", want: itemImage,
			page: `<meta property="og:image" content="https://cf.geekdo-images.com/og.jpg">` +
				`GEEK.geekitemPreload = {"item":{"imageurl":"https:\/\/cf.geekdo-images.com\/a__itemrep\/img\/x=\/fit-in\/246x300\/pic1.jpg"}}`},
		{name: "version page", want: "https://cf.geekdo-images.com/b__small/img/y=/fit-in/200x150/pic2.jpg",
			page: `<meta property="og:image" content="` + bggGenericImage + `">` +
				`<link rel="image_src" href="https://cf.geekdo-images.com/b__small/img/y=/fit-in/200x150/pic2.jpg">`},
		{name: "og fallback", want: "https://cf.geekdo-images.com/og.jpg?a=1&b=2",
			page: `<meta property="og:image" content="https://cf.geekdo-images.com/og.jpg?a=1&amp;b=2">`},
		{name: "only the generic logo", page: `<meta property="og:image" content="` + bggGenericImage + `">`, wantErr: true},
		{name: "no image", page: `<html></html>`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := bggImage(tt.page)
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Fatalf("bggImage = %q, %v; want %q, error %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestZacatrusImage(t *testing.T) {
	// Trimmed from https://zacatrus.es/secret-number.html: the main picture is not always first.
	page := `"data": [{"thumb":"https:\/\/zacatrus.es\/t\/other.jpg","img":"https:\/\/zacatrus.es\/i\/other.jpg","isMain":false},` +
		`{"thumb":"https:\/\/zacatrus.es\/t\/s.jpg","img":"https:\/\/zacatrus.es\/i\/s.jpg","full":"https:\/\/zacatrus.es\/f\/s.jpg","caption":"\"Secret Number\"","position":"1","isMain":true,"type":"image"}]`
	if got, err := zacatrusImage(page); err != nil || got != "https://zacatrus.es/i/s.jpg" {
		t.Fatalf("zacatrusImage = %q, %v", got, err)
	}
	if _, err := zacatrusImage(`<html></html>`); !errors.Is(err, errNoImage) {
		t.Fatalf("no gallery: err = %v, want errNoImage", err)
	}
}

func TestBGAImage(t *testing.T) {
	// Trimmed from https://en.boardgamearena.com/gamepanel?game=catan.
	page := `<meta property="og:image" content="https://x.boardgamearena.net/data/gamemedia/catan/box/en.png?h=1751536970" />`
	if got, err := bgaImage(page); err != nil || got != "https://x.boardgamearena.net/data/gamemedia/catan/box/en.png?h=1751536970" {
		t.Fatalf("bgaImage = %q, %v", got, err)
	}
	// Pages other than a game panel (home, game list) show the site banner.
	banner := `<meta property="og:image" content="https://x.boardgamearena.net/data/themereleases/261224-1011/img/mainsite/hero-banner.png" />`
	if _, err := bgaImage(banner); !errors.Is(err, errNoImage) {
		t.Fatalf("banner: err = %v, want errNoImage", err)
	}
}

func TestImageURLUnsupportedSite(t *testing.T) {
	if Supported("https://example.com/game") || !Supported("https://www.zacatrus.es/x.html") || !Supported("https://boardgamegeek.com/boardgame/1") ||
		!Supported("https://boardgamearena.com/gamepanel?game=catan") || !Supported("https://es.boardgamearena.com/gamepanel?game=catan") ||
		Supported("https://notboardgamearena.com/gamepanel?game=catan") {
		t.Fatal("Supported() disagrees with the site list")
	}
	if _, err := ImageURL(context.Background(), "https://example.com/game", "", ""); !errors.Is(err, ErrUnsupportedSite) {
		t.Fatalf("err = %v, want ErrUnsupportedSite", err)
	}
}

func TestGetPage(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/challenge" {
			w.Header().Set("Cf-Mitigated", "challenge")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Write([]byte("direct page"))
	}))
	defer site.Close()
	var solved string
	fs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		json.NewDecoder(r.Body).Decode(&req)
		solved, _ = req["url"].(string)
		json.NewEncoder(w).Encode(map[string]any{"status": "ok", "solution": map[string]any{"status": 200, "response": "solved page"}})
	}))
	defer fs.Close()
	ctx := context.Background()

	if page, err := getPage(ctx, site.URL+"/game", fs.URL); err != nil || page != "direct page" || solved != "" {
		t.Fatalf("plain page = %q, %v (flaresolverr asked for %q); want it read directly", page, err, solved)
	}
	if _, err := getPage(ctx, site.URL+"/challenge", ""); !errors.Is(err, ErrChallenge) {
		t.Fatalf("challenge without flaresolverr: err = %v, want ErrChallenge", err)
	}
	if page, err := getPage(ctx, site.URL+"/challenge", fs.URL+"/"); err != nil || page != "solved page" || solved != site.URL+"/challenge" {
		t.Fatalf("challenge = %q, %v (flaresolverr asked for %q); want it solved by flaresolverr", page, err, solved)
	}
}

func TestBGGThingID(t *testing.T) {
	for link, want := range map[string]string{
		"https://boardgamegeek.com/boardgame/13/catan":            "13",
		"https://www.BoardGameGeek.com/boardgameexpansion/926":    "926",
		"https://boardgamegeek.com/boardgameversion/123/first-ed": "",
		"https://boardgamegeek.com/boardgame/13x":                 "",
		"https://zacatrus.es/boardgame/13":                        "",
	} {
		if got := bggThingID(link); got != want {
			t.Errorf("bggThingID(%q) = %q, want %q", link, got, want)
		}
	}
}

func TestImageURLBGGAPI(t *testing.T) {
	var gotAuth, gotQuery string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotQuery = r.Header.Get("Authorization"), r.URL.RawQuery
		switch r.URL.Query().Get("id") {
		case "13":
			w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><items><item type="boardgame" id="13">` +
				`<thumbnail>https://cf.geekdo-images.com/t.jpg</thumbnail><image>` + "\n https://cf.geekdo-images.com/pic2419375.jpg </image></item></items>"))
		case "14":
			w.Write([]byte(`<items></items>`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer api.Close()
	orig := bggAPIBase
	bggAPIBase = api.URL
	t.Cleanup(func() { bggAPIBase = orig })
	ctx := context.Background()

	got, err := ImageURL(ctx, "https://boardgamegeek.com/boardgame/13/catan", "", "key")
	if err != nil || got != "https://cf.geekdo-images.com/pic2419375.jpg" {
		t.Fatalf("ImageURL = %q, %v", got, err)
	}
	if gotAuth != "Bearer key" || gotQuery != "id=13" {
		t.Errorf("request auth %q, query %q", gotAuth, gotQuery)
	}
	if _, err := ImageURL(ctx, "https://boardgamegeek.com/boardgame/14", "", "key"); !errors.Is(err, errNoImage) {
		t.Errorf("no item: err = %v, want errNoImage", err)
	}
	if _, err := ImageURL(ctx, "https://boardgamegeek.com/boardgame/15", "", "bad"); err == nil {
		t.Error("HTTP 401: want an error")
	}
}

func TestCheckRedirect(t *testing.T) {
	for target, ok := range map[string]bool{
		"https://en.boardgamearena.com/gamepanel?game=catan": true,
		"http://en.boardgamearena.com/gamepanel?game=catan":  false,
		"https://192.168.1.1/admin":                          false,
		"https://example.com/":                               false,
	} {
		req, _ := http.NewRequest(http.MethodGet, target, nil)
		if err := checkRedirect(req, nil); (err == nil) != ok {
			t.Errorf("%s: err = %v, want allowed %v", target, err, ok)
		}
	}
}
