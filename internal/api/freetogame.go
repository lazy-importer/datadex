package api

// FreeToGame adapter. Verified response shape (GET /api/games, no key):
// [{"id":540,"title":"Overwatch","thumbnail":"...","short_description":"...",
//   "game_url":"...","genre":"Shooter","platform":"PC (Windows)",
//   "publisher":"...","developer":"...","release_date":"2022-10-04",
//   "freetogame_profile_url":"..."}]

import (
	"context"
	"strconv"
	"strings"
	"time"

	"datadex/internal/models"
)

const ftgBase = "https://www.freetogame.com/api"

type FTGGame struct {
	ID               int    `json:"id"`
	Title            string `json:"title"`
	Thumbnail        string `json:"thumbnail"`
	ShortDescription string `json:"short_description"`
	GameURL          string `json:"game_url"`
	Genre            string `json:"genre"`
	Platform         string `json:"platform"`
	ReleaseDate      string `json:"release_date"`
	ProfileURL       string `json:"freetogame_profile_url"`
}

// FetchFreeToGame retrieves the free-to-play collection.
func (c *Client) FetchFreeToGame(ctx context.Context) ([]FTGGame, error) {
	var games []FTGGame
	if err := c.GetJSON(ctx, "freetogame", ftgBase+"/games", &games); err != nil {
		return nil, err
	}
	return games, nil
}

// ConvertFreeToGame normalizes a FreeToGame entry. All FTG games are free,
// so Price stays 0 and IsFree is true; ReleaseDate is already ISO-8601.
func ConvertFreeToGame(g FTGGame) models.Game {
	return models.Game{
		ID:          "ftg-" + strconv.Itoa(g.ID),
		Title:       g.Title,
		Description: g.ShortDescription,
		ImageURL:    g.Thumbnail,
		Platform:    g.Platform,
		Store:       "FreeToGame",
		IsFree:      true,
		ReleaseDate: NormalizeDate(g.ReleaseDate),
		Genre:       g.Genre,
		Source:      "freetogame",
		SourceURL:   PickURL(g.GameURL, g.ProfileURL),
	}
}

func PickURL(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// NormalizeDate converts common API date formats to ISO 8601 (YYYY-MM-DD).
// Unknown formats are returned trimmed, never fabricated.
func NormalizeDate(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	for _, layout := range []string{time.DateOnly, "Jan 2, 2006", "2006/01/02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format(time.DateOnly)
		}
	}
	return s
}
