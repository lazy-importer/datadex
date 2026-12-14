package catalog

// Search, filters, sort, pagination  all applied server-side in Go.
// Query-string handling lives here so handlers stay thin.

import (
	"net/url"
	"sort"
	"strconv"
	"strings"

	"datadex/internal/models"
)

// Query is the parsed, validated catalog query.
// Parse clamps invalid values instead of erroring on typos, except for
// explicitly malformed numbers, which callers surface as HTTP 400.
type Query struct {
	Search    string
	Platform  string
	PriceType string // "" | "free" | "paid"
	MinPrice  float64
	MaxPrice  float64
	Sort      string // title|title_desc|price_asc|price_desc|discount|release
	Page      int
	PerPage   int // 10 | 20 | 30 (clamped)
}

// ErrInvalidParam marks a malformed numeric query parameter.
type ErrInvalidParam struct{ Name, Value string }

func (e ErrInvalidParam) Error() string {
	return "invalid parameter " + e.Name + ": " + e.Value
}

// ParseQuery reads catalog parameters from a URL. Unknown values degrade to
// defaults; only malformed numbers or oversized inputs produce ErrInvalidParam.
func ParseQuery(vals url.Values) (Query, error) {
	search := strings.TrimSpace(vals.Get("q"))
	// Bonus M7 : limiter la recherche à 100 caractères, 400 au-delà.
	if len(search) > 100 {
		return Query{}, ErrInvalidParam{Name: "q", Value: "search term exceeds 100 characters"}
	}
	q := Query{
		Search:    search,
		Platform:  strings.TrimSpace(vals.Get("platform")),
		PriceType: vals.Get("price"),
		Sort:      vals.Get("sort"),
		Page:      1,
		PerPage:   20,
	}
	var err error
	if q.MinPrice, err = parsePositive(vals.Get("min"), "min"); err != nil {
		return q, err
	}
	if q.MaxPrice, err = parsePositive(vals.Get("max"), "max"); err != nil {
		return q, err
	}
	if v := vals.Get("page"); v != "" {
		p, perr := strconv.Atoi(v)
		if perr != nil || p < 1 {
			return q, ErrInvalidParam{Name: "page", Value: v}
		}
		q.Page = p
	}
	switch vals.Get("perPage") {
	case "10":
		q.PerPage = 10
	case "30":
		q.PerPage = 30
	case "", "20":
		q.PerPage = 20
	default:
		return q, ErrInvalidParam{Name: "perPage", Value: vals.Get("perPage")}
	}
	switch q.Sort {
	case "", "title", "title_desc", "price_asc", "price_desc", "discount", "release":
	default:
		q.Sort = ""
	}
	switch q.PriceType {
	case "", "free", "paid":
	default:
		q.PriceType = ""
	}
	return q, nil
}

func parsePositive(s, name string) (float64, error) {
	if s == "" {
		return 0, nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 {
		return 0, ErrInvalidParam{Name: name, Value: s}
	}
	return v, nil
}

// ApplySearch filters by title or store substring (case-insensitive).
func ApplySearch(games []models.Game, term string) []models.Game {
	term = strings.ToLower(strings.TrimSpace(term))
	if term == "" {
		return games
	}
	out := games[:0:0]
	for _, g := range games {
		if strings.Contains(strings.ToLower(g.Title), term) ||
			strings.Contains(strings.ToLower(g.Store), term) {
			out = append(out, g)
		}
	}
	return out
}

// ApplyFilters narrows by platform, free/paid and price range.
func ApplyFilters(games []models.Game, q Query) []models.Game {
	out := games[:0:0]
	for _, g := range games {
		if q.Platform != "" && !strings.EqualFold(g.Platform, q.Platform) {
			continue
		}
		switch q.PriceType {
		case "free":
			if !g.IsFree {
				continue
			}
		case "paid":
			if g.IsFree {
				continue
			}
		}
		price := g.Price
		if g.IsFree {
			price = 0
		}
		if price < q.MinPrice {
			continue
		}
		if q.MaxPrice > 0 && price > q.MaxPrice {
			continue
		}
		out = append(out, g)
	}
	return out
}

// ApplySort orders games. Stable: equal keys keep catalog order.
func ApplySort(games []models.Game, key string) []models.Game {
	out := games[:len(games):len(games)]
	switch key {
	case "title_desc":
		sort.SliceStable(out, func(i, j int) bool { return out[i].Title > out[j].Title })
	case "price_asc":
		sort.SliceStable(out, func(i, j int) bool { return priceOf(out[i]) < priceOf(out[j]) })
	case "price_desc":
		sort.SliceStable(out, func(i, j int) bool { return priceOf(out[i]) > priceOf(out[j]) })
	case "discount":
		sort.SliceStable(out, func(i, j int) bool { return out[i].Discount > out[j].Discount })
	case "release":
		sort.SliceStable(out, func(i, j int) bool { return out[i].ReleaseDate > out[j].ReleaseDate })
	default: // "title"
		sort.SliceStable(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	}
	return out
}

func priceOf(g models.Game) float64 {
	if g.IsFree {
		return 0
	}
	return g.Price
}

// Page is one slice of the paginated catalog.
type Page struct {
	Items      []models.Game
	Page       int
	PerPage    int
	Total      int
	TotalPages int
	HasPrev    bool
	HasNext    bool
}

// Paginate slices games into a page; out-of-range pages clamp to the last.
func Paginate(games []models.Game, q Query) Page {
	if q.PerPage < 1 {
		q.PerPage = 20
	}
	total := len(games)
	totalPages := (total + q.PerPage - 1) / q.PerPage
	if totalPages < 1 {
		totalPages = 1
	}
	page := q.Page
	if page > totalPages {
		page = totalPages
	}
	start := (page - 1) * q.PerPage
	if start > total {
		start = total
	}
	end := start + q.PerPage
	if end > total {
		end = total
	}
	return Page{
		Items:      games[start:end],
		Page:       page,
		PerPage:    q.PerPage,
		Total:      total,
		TotalPages: totalPages,
		HasPrev:    page > 1,
		HasNext:    page < totalPages,
	}
}

// Platforms lists distinct platform names, sorted, for filter dropdowns.
func Platforms(games []models.Game) []string {
	seen := map[string]bool{}
	var out []string
	for _, g := range games {
		if g.Platform != "" && !seen[g.Platform] {
			seen[g.Platform] = true
			out = append(out, g.Platform)
		}
	}
	sort.Strings(out)
	return out
}
