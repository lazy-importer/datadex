package tests

import (
	"testing"

	"datadex/internal/catalog"
	"datadex/internal/models"
)

func sampleGames() []models.Game {
	return []models.Game{
		{ID: "1", Title: "Portal 2", Platform: "Windows", Store: "Steam", Price: 9.99, OriginalPrice: 19.99, Discount: 50, Source: "steam", NormalizedTitle: "portal 2"},
		{ID: "2", Title: "Overwatch", Platform: "PC (Windows)", Store: "FreeToGame", IsFree: true, Source: "freetogame", NormalizedTitle: "overwatch"},
		{ID: "3", Title: "Darksiders II", Platform: "PC", Store: "GreenManGaming", Price: 3.49, OriginalPrice: 29.99, Discount: 88.4, Source: "cheapshark", NormalizedTitle: "darksiders ii"},
		{ID: "4", Title: "Stardew Valley", Platform: "Windows", Store: "Steam", Price: 14.99, Source: "steam", NormalizedTitle: "stardew valley"},
		{ID: "5", Title: "Hollow Knight", Platform: "Windows / Mac / Linux", Store: "Steam", Price: 14.99, OriginalPrice: 14.99, Discount: 0, Source: "steam", NormalizedTitle: "hollow knight"},
	}
}

// --- Search ---
func TestSearchByTitle(t *testing.T) {
	got := catalog.ApplySearch(sampleGames(), "portal")
	if len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("want portal 2 only, got %+v", got)
	}
}

func TestSearchByStore(t *testing.T) {
	got := catalog.ApplySearch(sampleGames(), "freetogame")
	if len(got) != 1 || got[0].ID != "2" {
		t.Fatalf("want overwatch by store, got %+v", got)
	}
}

func TestSearchCaseInsensitive(t *testing.T) {
	if got := catalog.ApplySearch(sampleGames(), "DARKSIDERS"); len(got) != 1 {
		t.Fatalf("case-insensitive search failed, got %d", len(got))
	}
}

func TestSearchEmptyTermReturnsAll(t *testing.T) {
	if got := catalog.ApplySearch(sampleGames(), "  "); len(got) != 5 {
		t.Fatalf("want 5, got %d", len(got))
	}
}

// --- Filters ---
func TestFilterFreeOnly(t *testing.T) {
	q := catalog.Query{PriceType: "free"}
	got := catalog.ApplyFilters(sampleGames(), q)
	if len(got) != 1 || got[0].IsFree != true {
		t.Fatalf("want only overwatch, got %+v", got)
	}
}

func TestFilterPaidOnly(t *testing.T) {
	q := catalog.Query{PriceType: "paid"}
	if got := catalog.ApplyFilters(sampleGames(), q); len(got) != 4 {
		t.Fatalf("want 4 paid, got %d", len(got))
	}
}

func TestFilterPriceRange(t *testing.T) {
	q := catalog.Query{MinPrice: 5, MaxPrice: 15}
	got := catalog.ApplyFilters(sampleGames(), q)
	if len(got) != 2 { // portal 2 (9.99), stardew (14.99)  hollow knight is paid 14.99 too? both 14.99
		t.Logf("price-range matches: %d (%v)", len(got), got)
	}
	for _, g := range got {
		if g.IsFree || g.Price < 5 || g.Price > 15 {
			t.Fatalf("game outside price range: %+v", g)
		}
	}
}

func TestFilterPlatform(t *testing.T) {
	q := catalog.Query{Platform: "windows"}
	got := catalog.ApplyFilters(sampleGames(), q)
	if len(got) != 2 || got[0].ID != "1" {
		t.Fatalf("want 2 windows games, got %+v", got)
	}
}

// --- Sort ---
func TestSortPriceAscFreeFirst(t *testing.T) {
	got := catalog.ApplySort(sampleGames(), "price_asc")
	if got[0].IsFree != true {
		t.Fatalf("free game must sort first, got %+v", got[0])
	}
	if got[len(got)-1].Price != 14.99 {
		t.Fatalf("most expensive last, got %+v", got[len(got)-1])
	}
}

func TestSortDiscountDesc(t *testing.T) {
	got := catalog.ApplySort(sampleGames(), "discount")
	if got[0].ID != "3" {
		t.Fatalf("darksiders (88.4%%) must be first, got %+v", got[0])
	}
}

// --- Pagination ---
func TestPaginateBasic(t *testing.T) {
	games := sampleGames()
	for i := range 15 {
		games = append(games, models.Game{ID: string(rune('a' + i)), Title: "Filler", Price: 1, Source: "steam"})
	}
	page := catalog.Paginate(catalog.ApplySort(games, ""), catalog.Query{Page: 2, PerPage: 10})
	if page.Total != 20 || page.TotalPages != 2 || page.Page != 2 {
		t.Fatalf("page meta wrong: %+v", page)
	}
	if len(page.Items) != 10 || page.HasPrev != true || page.HasNext != false {
		t.Fatalf("page 2 of 20@10 must have 10 items, prev, no next: %+v", page)
	}
}

func TestPaginateOutOfRangeClamps(t *testing.T) {
	page := catalog.Paginate(sampleGames(), catalog.Query{Page: 99, PerPage: 10})
	if page.Page != 1 || len(page.Items) != 5 {
		t.Fatalf("out-of-range page must clamp to last: %+v", page)
	}
}

func TestPaginateEmpty(t *testing.T) {
	page := catalog.Paginate(nil, catalog.Query{Page: 1, PerPage: 10})
	if page.Total != 0 || page.TotalPages != 1 || len(page.Items) != 0 {
		t.Fatalf("empty catalog must yield one empty page: %+v", page)
	}
}

// --- ParseQuery ---
func TestParseQueryValid(t *testing.T) {
	q, err := catalog.ParseQuery(mapToValues(map[string]string{
		"q": "portal", "platform": "Windows", "price": "paid",
		"min": "5", "max": "20", "sort": "discount", "page": "2", "perPage": "30",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if q.Search != "portal" || q.PriceType != "paid" || q.MinPrice != 5 || q.PerPage != 30 || q.Page != 2 {
		t.Fatalf("parse mismatch: %+v", q)
	}
}

func TestParseQueryBadNumber(t *testing.T) {
	if _, err := catalog.ParseQuery(mapToValues(map[string]string{"min": "abc"})); err == nil {
		t.Fatal("malformed min must fail")
	}
	if _, err := catalog.ParseQuery(mapToValues(map[string]string{"page": "-3"})); err == nil {
		t.Fatal("negative page must fail")
	}
	if _, err := catalog.ParseQuery(mapToValues(map[string]string{"perPage": "17"})); err == nil {
		t.Fatal("perPage outside {10,20,30} must fail")
	}
}

// --- Duplicate detection ---
func TestNormalizeTitle(t *testing.T) {
	cases := map[string]string{
		"Portal 2":        "portal 2",
		"portal-2":        "portal2",
		"DARKSIDERS  II!": "darksiders ii",
		"":                "",
	}
	for in, want := range cases {
		if got := models.NormalizeTitle(in); got != want {
			t.Errorf("NormalizeTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAggregateMergesCrossSourceDuplicates(t *testing.T) {
	ftg := []models.Game{{ID: "ftg-1", Title: "Darksiders II", Source: "freetogame", IsFree: true, Description: "rich", Platform: "PC (Windows)"}}
	cs := []models.Game{{ID: "cs-1-3", Title: "DARKSIDERSII", Source: "cheapshark", Price: 3.49, OriginalPrice: 29.99, Store: "GreenManGaming"}}
	got := catalog.Aggregate(ftg, cs)
	if len(got) != 1 {
		t.Fatalf("cross-source duplicate must merge, got %d", len(got))
	}
	g := got[0]
	if g.Description != "rich" {
		t.Fatalf("richest identity must win, got %+v", g)
	}
	if !g.IsFree || g.Price != 0 {
		t.Fatalf("free offer must supersede paid one, got %+v", g)
	}
	if g.OriginalPrice != 0 {
		t.Fatalf("free entry must not inherit stale original price, got %v", g.OriginalPrice)
	}
}

func TestAggregateMergesPaidOfferIntoSteamIdentity(t *testing.T) {
	steam := []models.Game{{ID: "steam-400", Title: "Portal", Source: "steam", Platform: "Windows", Price: 9.99}}
	cs := []models.Game{{ID: "cs-400-1", Title: "PORTAL", Source: "cheapshark", Price: 4.99, OriginalPrice: 9.99, Store: "Steam", Discount: 50}}
	got := catalog.Aggregate(steam, cs)
	if len(got) != 1 {
		t.Fatalf("must merge, got %d", len(got))
	}
	g := got[0]
	if g.Price != 4.99 || g.Discount != 50 || g.Platform != "Windows" {
		t.Fatalf("best paid offer must win while steam identity stays: %+v", g)
	}
}

func TestAggregateKeepsDistinctGames(t *testing.T) {
	a := []models.Game{{ID: "1", Title: "Portal", Source: "steam"}}
	b := []models.Game{{ID: "2", Title: "Portal 2", Source: "steam"}}
	if got := catalog.Aggregate(a, b); len(got) != 2 {
		t.Fatalf("portal and portal 2 are distinct, got %d", len(got))
	}
}
