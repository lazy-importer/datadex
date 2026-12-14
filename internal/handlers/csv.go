package handlers

// CSV export shared by the filtered-catalog export route.

import (
	"encoding/csv"
	"io"
	"strconv"

	"datadex/internal/models"
)

// writeCSV streams the games as RFC 4180 CSV.
func writeCSV(w io.Writer, games []models.Game) {
	cw := csv.NewWriter(w)
	defer cw.Flush()
	_ = cw.Write([]string{
		"id", "title", "platform", "store", "price", "original_price",
		"is_free", "discount", "release_date", "genre", "source", "source_url",
	})
	for _, g := range games {
		_ = cw.Write([]string{
			g.ID, g.Title, g.Platform, g.Store,
			strconv.FormatFloat(g.Price, 'f', 2, 64),
			strconv.FormatFloat(g.OriginalPrice, 'f', 2, 64),
			strconv.FormatBool(g.IsFree),
			strconv.FormatFloat(g.Discount, 'f', 1, 64),
			g.ReleaseDate, g.Genre, g.Source, g.SourceURL,
		})
	}
}
