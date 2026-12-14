// Package catalog aggregates the unified catalog from all API sources.
package catalog

import (
	"strings"

	"datadex/internal/models"
)

// dedupeKey merges cross-source titles. CheapShark gives internalName
// ("DARKSIDERSII"), FreeToGame gives display titles ("Darksiders II"):
// dropping spaces aligns them without collapsing distinct games, because
// only alphanumeric characters survive.
func dedupeKey(g models.Game) string {
	k := models.NormalizeTitle(g.NormalizedTitle)
	return strings.ReplaceAll(k, " ", "")
}

// Aggregate merges source lists, detecting duplicates and merging store
// offers for the same game. A merged entry keeps the first-seen game's
// display metadata (priority: freetogame > steam > cheapshark, i.e. the
// richest metadata first) and lists every store offer.
func Aggregate(lists ...[]models.Game) []models.Game {
	byKey := map[string]int{} // dedupe key -> index in out
	var out []models.Game

	for _, list := range lists {
		for _, g := range list {
			if g.Title == "" {
				continue
			}
			g.NormalizedTitle = models.NormalizeTitle(g.Title)
			key := dedupeKey(g)
			if idx, ok := byKey[key]; ok {
				out[idx] = mergeGames(out[idx], g)
				continue
			}
			byKey[key] = len(out)
			out = append(out, g)
		}
	}
	return out
}

// mergeGames folds one duplicate into an existing entry.
func mergeGames(keep, dup models.Game) models.Game {
	// Richer display metadata wins for identity fields, but the result must
	// still carry the merged facts (price, store offers) from both sides.
	if betterIdentity(keep.Source, dup.Source) {
		merged := dup
		merged.ID = keep.ID // keep the ID stable once seen
		merged.NormalizedTitle = keep.NormalizedTitle
		// Carry over facts the upgraded identity lacks.
		if !merged.IsFree && merged.Price == 0 && keep.Price > 0 {
			merged.Price = keep.Price
			merged.Store = keep.Store
			merged.SourceURL = keep.SourceURL
		}
		if !merged.IsFree && merged.OriginalPrice == 0 {
			merged.OriginalPrice = keep.OriginalPrice
		}
		if !merged.IsFree && keep.Discount > merged.Discount {
			merged.Discount = keep.Discount
		}
		if merged.IsFree {
			merged.Price, merged.OriginalPrice, merged.Discount = 0, 0, 0
		}
		if !keep.IsFree && merged.IsFree {
			// A free offer supersedes a paid one.
			merged.IsFree = true
			merged.Price = 0
		}
		return merged
	}
	// Keep's identity wins; adopt dup's facts only where keep lacks them.
	if keep.ImageURL == "" {
		keep.ImageURL = dup.ImageURL
	}
	if keep.Genre == "" {
		keep.Genre = dup.Genre
	}
	if keep.ReleaseDate == "" {
		keep.ReleaseDate = dup.ReleaseDate
	}
	if keep.Description == "" {
		keep.Description = dup.Description
	}
	if keep.SourceURL == "" {
		keep.SourceURL = dup.SourceURL
	}
	// Price: best (lowest) current offer, preserving the other store as
	// the "original" reference when it explains the discount.
	if !keep.IsFree && dup.IsFree {
		keep.IsFree = true
		keep.Price = 0
	} else if !keep.IsFree && dup.Price > 0 && (keep.Price == 0 || dup.Price < keep.Price) {
		if keep.OriginalPrice == 0 {
			keep.OriginalPrice = keep.Price
		}
		keep.Price = dup.Price
		keep.Store = dup.Store
		keep.SourceURL = dup.SourceURL
		if dup.Discount > keep.Discount {
			keep.Discount = dup.Discount
		}
	} else if keep.Price == 0 && !keep.IsFree && dup.Price > 0 {
		keep.Price = dup.Price
		keep.Store = dup.Store
	}
	if keep.OriginalPrice == 0 && dup.OriginalPrice > 0 {
		keep.OriginalPrice = dup.OriginalPrice
	}
	if dup.Discount > keep.Discount {
		keep.Discount = dup.Discount
	}
	if keep.IsFree {
		// A free entry carries no price facts.
		keep.Price, keep.OriginalPrice, keep.Discount = 0, 0, 0
	}
	return keep
}

// betterIdentity reports whether src's metadata should replace the current
// identity. FreeToGame carries descriptions and release dates; Steam carries
// platform detail; CheapShark carries store-level pricing.
var identityRank = map[string]int{"freetogame": 3, "steam": 2, "cheapshark": 1}

func betterIdentity(current, incoming string) bool {
	return identityRank[incoming] > identityRank[current]
}
