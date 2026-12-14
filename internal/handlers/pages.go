package handlers

import (
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"datadex/internal/api"
	"datadex/internal/catalog"
	"datadex/internal/models"
	"datadex/internal/services"
	"datadex/internal/visualization"
)

// Pages binds the concrete service to the render helpers.
type Pages struct {
	Server
	SVC *services.Services
}

// NewPages initialise le gestionnaire de pages avec le serveur et les templates.
func NewPages(svc *services.Services, fallbackPath string, tmpl *template.Template) *Pages {
	return &Pages{
		Server: Server{
			Templates:    tmpl,
			FallbackPath: fallbackPath,
		},
		SVC: svc,
	}
}

// snapshot returns the aggregated catalog, mapping a dead upstream to
// 502 (broken) or 504 (timed out). On error it has already written the
// error page; callers must check err before using games.
func (p *Pages) snapshot(w http.ResponseWriter, r *http.Request) ([]models.Game, error) {
	games, err := p.SVC.Snapshot(r.Context(), p.FallbackPath)
	if err != nil {
		status := http.StatusBadGateway
		var apiErr *api.Error
		if errors.As(err, &apiErr) && apiErr.IsTimeout() {
			status = http.StatusGatewayTimeout
		}
		p.errPage(w, r, status)
		return nil, err
	}
	return games, nil
}

// NotFound renders the styled 404 page for unknown routes.
func (p *Pages) NotFound(w http.ResponseWriter, r *http.Request) {
	p.errPage(w, r, http.StatusNotFound)
}

// ---------- Home ----------

type homeData struct {
	Total, Free, Paid int
	Platforms         []string
	RecentDeals       []models.Game
}

func (p *Pages) Home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		p.errPage(w, r, http.StatusNotFound)
		return
	}
	games, err := p.snapshot(w, r)
	if err != nil {
		return
	}
	d := homeData{Total: len(games), Platforms: catalog.Platforms(games)}
	for _, g := range games {
		if g.IsFree {
			d.Free++
		} else {
			d.Paid++
		}
	}
	d.RecentDeals = topDiscounts(games, 6)

	p.render(w, http.StatusOK, "home.tmpl", baseData{
		Lang: lang(r), LangQ: langQ(r), Title: "Home", Path: "/", Data: d,
	})
}

func topDiscounts(games []models.Game, n int) []models.Game {
	var deals []models.Game
	for _, g := range games {
		if g.Discount > 0 {
			deals = append(deals, g)
		}
	}
	// stable selection: sort by discount desc, take n
	for i := 1; i < len(deals); i++ {
		for j := i; j > 0 && deals[j].Discount > deals[j-1].Discount; j-- {
			deals[j], deals[j-1] = deals[j-1], deals[j]
		}
	}
	if len(deals) > n {
		deals = deals[:n]
	}
	return deals
}

// ---------- Catalog ----------

type catalogData struct {
	Q         catalog.Query
	Page      catalog.Page
	Platforms []string
	QueryStr  string // current query minus page, for pagination links
	PrevURL   string // fully escaped URL, ready for href
	NextURL   string // fully escaped URL, ready for href
	CSVURL    string // fully escaped export URL with active filters
}

// buildQueryStr keeps every filter while changing pages (preserve filters).
func buildQueryStr(vals url.Values, q catalog.Query) string {
	out := url.Values{}
	if q.Search != "" {
		out.Set("q", q.Search)
	}
	if q.Platform != "" {
		out.Set("platform", q.Platform)
	}
	if q.PriceType != "" {
		out.Set("price", q.PriceType)
	}
	if q.MinPrice > 0 {
		out.Set("min", strconv.FormatFloat(q.MinPrice, 'f', -1, 64))
	}
	if q.MaxPrice > 0 {
		out.Set("max", strconv.FormatFloat(q.MaxPrice, 'f', -1, 64))
	}
	if q.Sort != "" {
		out.Set("sort", q.Sort)
	}
	if q.PerPage != 20 {
		out.Set("perPage", strconv.Itoa(q.PerPage))
	}
	if l := vals.Get("lang"); l != "" {
		out.Set("lang", l)
	}
	return out.Encode()
}

func (p *Pages) Catalog(w http.ResponseWriter, r *http.Request) {
	vals := r.URL.Query()
	q, err := catalog.ParseQuery(vals)
	if err != nil {
		p.errPage(w, r, http.StatusBadRequest)
		return
	}
	games, err := p.snapshot(w, r)
	if err != nil {
		return
	}
	games = catalog.ApplySort(
		catalog.ApplyFilters(catalog.ApplySearch(games, q.Search), q), q.Sort)
	page := catalog.Paginate(games, q)

	qs := buildQueryStr(vals, q)
	prev, next, csvURL := "", "", "/export.csv"
	if qs != "" {
		qs = "?" + qs + "&"
		csvURL = "/export.csv?" + strings.TrimPrefix(qs, "?")
	} else {
		qs = "?"
	}
	if page.HasPrev {
		prev = "/catalog" + qs + "page=" + strconv.Itoa(page.Page-1)
	}
	if page.HasNext {
		next = "/catalog" + qs + "page=" + strconv.Itoa(page.Page+1)
	}

	p.render(w, http.StatusOK, "catalog.tmpl", baseData{
		Lang: lang(r), LangQ: langQ(r), Title: "Catalog", Path: "/catalog",
		Data: catalogData{Q: q, Page: page, Platforms: catalog.Platforms(games), QueryStr: qs, PrevURL: prev, NextURL: next, CSVURL: csvURL},
	})
}

// ExportCSV streams the filtered catalog as CSV (B5).
func (p *Pages) ExportCSV(w http.ResponseWriter, r *http.Request) {
	q, err := catalog.ParseQuery(r.URL.Query())
	if err != nil {
		p.errPage(w, r, http.StatusBadRequest)
		return
	}
	all, serr := p.snapshot(w, r)
	if serr != nil {
		return
	}
	games := catalog.ApplySort(
		catalog.ApplyFilters(catalog.ApplySearch(all, q.Search), q), q.Sort)

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="catalog.csv"`)
	writeCSV(w, games)
}

// ---------- Game detail ----------

type GameDetailData struct {
	models.Game
	IsFav bool
}

func (p *Pages) Game(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/game/")
	if id == "" {
		p.errPage(w, r, http.StatusBadRequest)
		return
	}
	all, err := p.snapshot(w, r)
	if err != nil {
		return
	}
	g, ok := services.ByID(all, id)
	if !ok {
		p.errPage(w, r, http.StatusNotFound)
		return
	}

	isFav := false
	if p.SVC != nil && p.SVC.Favorites != nil {
		isFav = p.SVC.Favorites.Has(g.ID)
	}

	d := GameDetailData{
		Game:  g,
		IsFav: isFav,
	}

	p.render(w, http.StatusOK, "game.tmpl", baseData{
		Lang: lang(r), LangQ: langQ(r), Title: g.Title, Path: "/game/" + id, Data: d,
	})
}

// ---------- Discovery (B3) ----------

func (p *Pages) Discovery(w http.ResponseWriter, r *http.Request) {
	games, err := p.snapshot(w, r)
	if err != nil {
		return
	}
	if len(games) == 0 {
		p.render(w, http.StatusOK, "discovery.tmpl", baseData{
			Lang: lang(r), LangQ: langQ(r), Title: "Discovery", Path: "/discovery",
			Data: nil,
		})
		return
	}
	g := games[randomInt(len(games))]
	p.render(w, http.StatusOK, "discovery.tmpl", baseData{
		Lang: lang(r), LangQ: langQ(r), Title: "Discovery", Path: "/discovery", Data: g,
	})
}

// ---------- Statistics (B6 & M6) ----------

type statsData struct {
	Bar          template.HTML
	BarSummary   string
	Curve        template.HTML
	CurveSummary string
	Pie          template.HTML
	From         int
}

func (p *Pages) Statistics(w http.ResponseWriter, r *http.Request) {
	games, err := p.snapshot(w, r)
	if err != nil {
		return
	}
	barSVG, barSummary := visualization.PlatformBarsWithSummary(games, 8)
	curveSVG, curveSummary := visualization.ReleaseCurve(games)
	d := statsData{
		Bar:          template.HTML(barSVG),
		BarSummary:   barSummary,
		Curve:        template.HTML(curveSVG),
		CurveSummary: curveSummary,
		Pie:          template.HTML(visualization.FreePaidPie(games)),
		From:         len(games),
	}
	p.render(w, http.StatusOK, "statistics.tmpl", baseData{
		Lang: lang(r), LangQ: langQ(r), Title: "Statistics", Path: "/statistics", Data: d,
	})
}

// ---------- Comparer (B4) ----------

type compareData struct {
	QueryA       string
	QueryB       string
	A            models.Game
	B            models.Game
	FoundA       bool
	FoundB       bool
	Choices      []models.Game // liste complète pour l'autocomplétion
	DiffProperty string        // propriété où ils diffèrent le plus
	IsSame       bool          // a == b
}

// findGame cherche un jeu par ID exact, par suffixe d'ID (ex: "2373980" pour "steam-2373980", "621" pour "ftg-621"),
// par titre exact, ou par inclusion de titre (insensible à la casse).
func findGame(games []models.Game, query string) (models.Game, bool) {
	query = strings.TrimSpace(query)
	if query == "" {
		return models.Game{}, false
	}
	// 1. Recherche par ID exact (ex: "steam-2373980", "ftg-621")
	for _, g := range games {
		if strings.EqualFold(g.ID, query) {
			return g, true
		}
	}
	// 2. Recherche par suffixe d'ID numérique (ex: "2373980" matche "steam-2373980", "621" matche "ftg-621")
	for _, g := range games {
		if strings.HasSuffix(g.ID, "-"+query) {
			return g, true
		}
	}
	// 3. Recherche par Titre exact (insensible à la casse)
	for _, g := range games {
		if strings.EqualFold(g.Title, query) {
			return g, true
		}
	}
	// 4. Recherche par ID partiel
	lower := strings.ToLower(query)
	for _, g := range games {
		if strings.Contains(strings.ToLower(g.ID), lower) {
			return g, true
		}
	}
	// 5. Recherche par sous-chaîne du titre
	for _, g := range games {
		if strings.Contains(strings.ToLower(g.Title), lower) {
			return g, true
		}
	}
	return models.Game{}, false
}

func highlightDiff(a, b models.Game) string {
	if a.Price != b.Price {
		return "price"
	}
	if a.Discount != b.Discount {
		return "discount"
	}
	if a.Platform != b.Platform {
		return "platform"
	}
	if a.Store != b.Store {
		return "store"
	}
	return ""
}

func (p *Pages) Comparer(w http.ResponseWriter, r *http.Request) {
	games, err := p.snapshot(w, r)
	if err != nil {
		return
	}
	choices := make([]models.Game, len(games))
	copy(choices, games)
	sort.Slice(choices, func(i, j int) bool { return choices[i].Title < choices[j].Title })

	aKey := strings.TrimSpace(r.URL.Query().Get("a"))
	bKey := strings.TrimSpace(r.URL.Query().Get("b"))

	if aKey == "" || bKey == "" {
		// Vue formulaire de sélection : on fournit toujours Choices et les valeurs pré-remplies
		p.render(w, http.StatusOK, "comparer.tmpl", baseData{
			Lang: lang(r), LangQ: langQ(r), Title: "Compare", Path: "/comparer",
			Data: compareData{
				QueryA:  aKey,
				QueryB:  bKey,
				Choices: choices,
			},
		})
		return
	}

	ga, oka := findGame(games, aKey)
	gb, okb := findGame(games, bKey)

	status := http.StatusOK
	if !oka || !okb {
		status = http.StatusNotFound
	}

	p.render(w, status, "comparer.tmpl", baseData{
		Lang: lang(r), LangQ: langQ(r), Title: "Compare", Path: "/comparer",
		Data: compareData{
			QueryA:       aKey,
			QueryB:       bKey,
			A:            ga,
			B:            gb,
			FoundA:       oka,
			FoundB:       okb,
			Choices:      choices,
			DiffProperty: highlightDiff(ga, gb),
			IsSame:       oka && okb && (ga.ID == gb.ID),
		},
	})
}

// ---------- About ----------

func (p *Pages) About(w http.ResponseWriter, r *http.Request) {
	p.render(w, http.StatusOK, "about.tmpl", baseData{
		Lang: lang(r), LangQ: langQ(r), Title: "About", Path: "/about", Data: nil,
	})
}

// ---------- Favorites ----------

func (p *Pages) Favorites(w http.ResponseWriter, r *http.Request) {
	ids := p.SVC.Favorites.List()
	games, err := p.snapshot(w, r)
	if err != nil {
		return
	}
	var favs []models.Game
	for _, id := range ids {
		if g, ok := services.ByID(games, id); ok {
			favs = append(favs, g)
		}
	}
	p.render(w, http.StatusOK, "favorites.tmpl", baseData{
		Lang: lang(r), LangQ: langQ(r), Title: "Favorites", Path: "/favorites", Data: favs,
	})
}

func (p *Pages) FavAdd(w http.ResponseWriter, r *http.Request) {
	p.favToggle(w, r, true)
}

func (p *Pages) FavRemove(w http.ResponseWriter, r *http.Request) {
	p.favToggle(w, r, false)
}

func (p *Pages) favToggle(w http.ResponseWriter, r *http.Request, add bool) {
	if r.Method != http.MethodPost {
		p.errPage(w, r, http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		p.errPage(w, r, http.StatusBadRequest)
		return
	}

	id := r.PostFormValue("id")
	if id == "" {
		p.errPage(w, r, http.StatusBadRequest)
		return
	}
	title := r.PostFormValue("title")
	back := r.PostFormValue("back")
	if back == "" || !strings.HasPrefix(back, "/") || strings.HasPrefix(back, "//") {
		back = "/catalog"
	}
	if add {
		p.SVC.Favorites.Add(id, title)
	} else {
		p.SVC.Favorites.Remove(id)
	}
	http.Redirect(w, r, back, http.StatusSeeOther)
}

// ---------- API Elements (Bonus M8) ----------

type APIResponse struct {
	Total    int           `json:"total"`
	Page     int           `json:"page"`
	Pages    int           `json:"pages"`
	Elements []models.Game `json:"elements"`
}

type APIError struct {
	Erreur string `json:"erreur"`
}

// APIElements sert la collection filtrée au format JSON (Bonus M8).
func (p *Pages) APIElements(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	vals := r.URL.Query()
	q, err := catalog.ParseQuery(vals)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(APIError{Erreur: "paramètre invalide"})
		return
	}

	games, err := p.SVC.Snapshot(r.Context(), p.FallbackPath)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(APIError{Erreur: "service indisponible"})
		return
	}

	filtered := catalog.ApplySort(
		catalog.ApplyFilters(catalog.ApplySearch(games, q.Search), q), q.Sort)
	pageData := catalog.Paginate(filtered, q)

	resp := APIResponse{
		Total:    pageData.Total,
		Page:     pageData.Page,
		Pages:    pageData.TotalPages,
		Elements: pageData.Items,
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}
