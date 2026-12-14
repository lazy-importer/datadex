// Package models defines the unified game structure shared by all sources.
package models

import (
	"strings"
	"unicode"
)

// Game is the normalized representation of a game from any external source.
// Zero-value fields mean "unknown": the catalog never invents data.
type Game struct {
	ID            string  `json:"id"`
	Title         string  `json:"title"`
	Description   string  `json:"description,omitempty"`
	ImageURL      string  `json:"image_url,omitempty"`
	Platform      string  `json:"platform,omitempty"`
	Store         string  `json:"store,omitempty"`
	Price         float64 `json:"price"`          // 0 when free or unknown
	OriginalPrice float64 `json:"original_price"` // 0 when unknown
	IsFree        bool    `json:"is_free"`
	Discount      float64 // percent saved, 0 when not on sale
	ReleaseDate   string  `json:"release_date,omitempty"` // ISO 8601 when known
	Genre         string  `json:"genre,omitempty"`
	Source        string  `json:"source"` // "freetogame" | "cheapshark" | "steam"
	SourceURL     string  `json:"source_url,omitempty"`

	// NormalizedTitle backs duplicate detection; not rendered.
	NormalizedTitle string `json:"-"`
}

// Steam app id (when known) is used to link CheapShark deals to Steam apps.
// CheapShark carries steamAppID directly; FreeToGame never does.

// NormalizeTitle lowercases and strips punctuation so "Portal 2" and
// "portal-2" collide while distinct titles ("Portal", "Portal 2") stay
// distinct. Shared by every adapter and by duplicate detection.
func NormalizeTitle(t string) string {
	var b []rune
	lastSpace := false
	for _, r := range strings.ToLower(t) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b = append(b, r)
			lastSpace = false
		case r == ' ' && !lastSpace && len(b) > 0:
			b = append(b, ' ')
			lastSpace = true
		}
	}
	return strings.TrimRight(string(b), " ")
}
