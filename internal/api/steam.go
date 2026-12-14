package api

// Steam adapter.
//
// Verified behavior (live, keyless):
//   - https://store.steampowered.com/api/storesearch/?term=...&cc=us&l=en
//     works without a key: {"total":N,"items":[{"type":"app","name","id",
//     "price":{"currency","initial","final"},"tiny_image","platforms":{...}}]}
//     (prices in cents; absent price object = free or unavailable).
//   - https://store.steampowered.com/api/appdetails?appids=ID&cc=us
//     works without a key; the `filters` query limits payload weight
//     (release_date, genres, platforms come through; header_image only
//     arrives with the full response).
//   - api.steampowered.com endpoints (ISteamApps/GetAppList, IStoreService)
//     are key-gated: 403 "Access is denied" without STEAM_API_KEY.
//
// STEAM_API_KEY is therefore optional: the site stays fully functional
// without it and never logs or exposes the key.

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"datadex/internal/models"
)

const steamBase = "https://store.steampowered.com/api"

type SteamSearchItem struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	ID    int64  `json:"id"`
	Price *struct {
		Initial int64 `json:"initial"`
		Final   int64 `json:"final"`
	} `json:"price"`
	TinyImage  string `json:"tiny_image"`
	Platformsb struct {
		Windows bool `json:"windows"`
		Mac     bool `json:"mac"`
		Linux   bool `json:"linux"`
	} `json:"platforms"`
}

type steamSearchResp struct {
	Total int               `json:"total"`
	Items []SteamSearchItem `json:"items"`
}

type SteamAppDetails struct {
	Type        string `json:"type"`
	Name        string `json:"name"`
	IsFree      bool   `json:"is_free"`
	SteamAppID  int64  `json:"steam_appid"`
	HeaderImage string `json:"header_image"`
	ReleaseDate struct {
		ComingSoon bool   `json:"coming_soon"`
		Date       string `json:"date"`
	} `json:"release_date"`
	Genres []struct {
		Description string `json:"description"`
	} `json:"genres"`
	Platforms struct {
		Windows bool `json:"windows"`
		Mac     bool `json:"mac"`
		Linux   bool `json:"linux"`
	} `json:"platforms"`
	PriceOverview *struct {
		Final            float64 `json:"final"`
		InitialFormatted string  `json:"initial_formatted"`
		DiscountPercent  int     `json:"discount_percent"`
	} `json:"price_overview"`
}

// SteamAPIKey reads the optional key from the environment.
func SteamAPIKey() string { return os.Getenv("STEAM_API_KEY") }

// FetchSteamApps searches Steam apps by term (works keyless).
func (c *Client) FetchSteamApps(ctx context.Context, term string, limit int) ([]SteamSearchItem, error) {
	if limit <= 0 || limit > 50 {
		limit = 25
	}
	var resp steamSearchResp
	u := fmt.Sprintf("%s/storesearch/?term=%s&cc=us&l=en", steamBase, url.QueryEscape(term))
	if err := c.GetJSON(ctx, "steam", u, &resp); err != nil {
		return nil, err
	}
	if len(resp.Items) > limit {
		resp.Items = resp.Items[:limit]
	}
	return resp.Items, nil
}

// FetchSteamAppDetails fetches release date, genres, platforms, price for one app.
func (c *Client) FetchSteamAppDetails(ctx context.Context, appID int64) (*SteamAppDetails, error) {
	var wrapper map[string]struct {
		Success bool             `json:"success"`
		Data    *SteamAppDetails `json:"data"`
	}
	u := fmt.Sprintf("%s/appdetails?appids=%d&cc=us&filters=basic,release_date,genres,platforms", steamBase, appID)
	if err := c.GetJSON(ctx, "steam", u, &wrapper); err != nil {
		return nil, err
	}
	r, ok := wrapper[strconv.FormatInt(appID, 10)]
	if !ok || !r.Success || r.Data == nil {
		return nil, &Error{Source: "steam", Status: 404, Err: fmt.Errorf("app %d not found", appID)}
	}
	return r.Data, nil
}

// ConvertSteamSearch normalizes a storesearch item.
func ConvertSteamSearch(it SteamSearchItem) models.Game {
	g := models.Game{
		ID:        "steam-" + strconv.FormatInt(it.ID, 10),
		Title:     it.Name,
		ImageURL:  it.TinyImage,
		Platform:  steamPlatform(it.Platformsb),
		Store:     "Steam",
		Source:    "steam",
		SourceURL: fmt.Sprintf("https://store.steampowered.com/app/%d/", it.ID),
	}
	if it.Price != nil && it.Price.Final > 0 {
		g.Price = float64(it.Price.Final) / 100
		if it.Price.Initial > it.Price.Final {
			g.OriginalPrice = float64(it.Price.Initial) / 100
			g.Discount = 100 * (1 - float64(it.Price.Final)/float64(it.Price.Initial))
		}
	} else {
		g.IsFree = true
	}
	g.NormalizedTitle = models.NormalizeTitle(g.Title)
	return g
}

// EnrichSteamApp overlays appdetails facts (release, genre, description) on a Game.
// Missing details leave the game untouched.
func EnrichSteamApp(g *models.Game, d *SteamAppDetails) {
	if d == nil {
		return
	}
	if d.ReleaseDate.Date != "" && !d.ReleaseDate.ComingSoon {
		g.ReleaseDate = NormalizeDate(d.ReleaseDate.Date)
	}
	if len(d.Genres) > 0 {
		names := make([]string, 0, len(d.Genres))
		for _, ge := range d.Genres {
			names = append(names, ge.Description)
		}
		g.Genre = strings.Join(names, ", ")
	}
	switch {
	case d.Platforms.Windows && d.Platforms.Mac && d.Platforms.Linux:
		g.Platform = "Windows / Mac / Linux"
	case d.Platforms.Windows:
		g.Platform = "Windows"
	}
}

func steamPlatform(p struct {
	Windows bool `json:"windows"`
	Mac     bool `json:"mac"`
	Linux   bool `json:"linux"`
}) string {
	switch {
	case p.Windows && p.Mac && p.Linux:
		return "Windows / Mac / Linux"
	case p.Windows && p.Mac:
		return "Windows / Mac"
	case p.Windows && p.Linux:
		return "Windows / Linux"
	case p.Windows:
		return "Windows"
	case p.Mac:
		return "Mac"
	case p.Linux:
		return "Linux"
	}
	return "PC"
}
