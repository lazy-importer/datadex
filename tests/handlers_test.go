package tests

// Handler-level tests: run the real mux over an in-memory snapshot and
// assert routes, statuses, security headers and CSV export.

import (
	"encoding/csv"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"datadex/internal/handlers"
	"datadex/internal/models"
	"datadex/internal/services"
	"datadex/internal/storage"
)

func mapToValues(m map[string]string) url.Values {
	v := url.Values{}
	for k, val := range m {
		v.Set(k, val)
	}
	return v
}

func loadTemplates(t *testing.T) *template.Template {
	t.Helper()
	tmpl := template.New("").Funcs(handlers.TemplateFuncs())
	for _, pattern := range []string{
		"../templates/layouts/*.tmpl",
		"../templates/components/*.tmpl",
		"../templates/pages/*.tmpl",
	} {
		var err error
		tmpl, err = tmpl.ParseGlob(pattern)
		if err != nil {
			t.Fatalf("load templates %s: %v", pattern, err)
		}
	}
	return tmpl
}

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	dir := t.TempDir()
	favPath := filepath.Join(dir, "favorites.json")
	fallbackPath := filepath.Join(dir, "fallback.json")

	// Seed a deterministic fallback catalog (no network in tests).
	fb := []models.Game{
		{ID: "steam-400", Title: "Portal", Platform: "Windows", Store: "Steam", Price: 9.99, ReleaseDate: "2007-10-10", Source: "steam"},
		{ID: "steam-620", Title: "Portal 2", Platform: "Windows", Store: "Steam", Price: 9.99, ReleaseDate: "2011-04-19", Source: "steam"},
		{ID: "ftg-540", Title: "Overwatch", Platform: "PC (Windows)", Store: "FreeToGame", IsFree: true, ReleaseDate: "2016-05-24", Source: "freetogame"},
	}
	storage.SaveFallback(fallbackPath, fb)

	svc := services.New(time.Second, favPath, fallbackPath)
	svc.Cache.Seed(fb) // bypass network entirely

	pages := handlers.NewPages(svc, fallbackPath, loadTemplates(t))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", pages.Home)
	mux.HandleFunc("GET /catalog", pages.Catalog)
	mux.HandleFunc("GET /game/", pages.Game)
	mux.HandleFunc("GET /favorites", pages.Favorites)
	mux.HandleFunc("POST /favorites/add", pages.FavAdd)
	mux.HandleFunc("POST /favorites/remove", pages.FavRemove)
	mux.HandleFunc("GET /discovery", pages.Discovery)
	mux.HandleFunc("GET /decouverte", pages.Discovery)
	mux.HandleFunc("GET /statistics", pages.Statistics)
	mux.HandleFunc("GET /statistiques", pages.Statistics)
	mux.HandleFunc("GET /export.csv", pages.ExportCSV)
	mux.HandleFunc("GET /comparer", pages.Comparer)
	mux.HandleFunc("GET /about", pages.About)
	mux.HandleFunc("GET /api/elements", pages.APIElements)

	srv := httptest.NewServer(pages.Middleware(mux))
	t.Cleanup(srv.Close)
	return srv
}

func get(t *testing.T, url string) *http.Response {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestHome200(t *testing.T) {
	srv := newServer(t)
	resp := get(t, srv.URL+"/")
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("home: %d", resp.StatusCode)
	}
}

func TestCatalogSearchFilterPaginate(t *testing.T) {
	srv := newServer(t)

	// search narrows
	resp := get(t, srv.URL+"/catalog?q=portal")
	if resp.StatusCode != 200 {
		t.Fatalf("catalog search: %d", resp.StatusCode)
	}
	resp.Body.Close()

	// free filter
	resp = get(t, srv.URL+"/catalog?price=free")
	if resp.StatusCode != 200 {
		t.Fatalf("catalog free: %d", resp.StatusCode)
	}
	resp.Body.Close()

	// pagination + perPage
	resp = get(t, srv.URL+"/catalog?page=1&perPage=10")
	if resp.StatusCode != 200 {
		t.Fatalf("catalog page: %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestCatalogInvalidParams400(t *testing.T) {
	srv := newServer(t)
	for _, q := range []string{"?min=abc", "?page=-1", "?perPage=17", "?max=zz"} {
		resp := get(t, srv.URL+"/catalog"+q)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest && resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("catalog%s: want 400, got %d", q, resp.StatusCode)
		}
	}
}

func TestGame404And200(t *testing.T) {
	srv := newServer(t)
	resp := get(t, srv.URL+"/game/does-not-exist")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown game: want 404, got %d", resp.StatusCode)
	}
	resp = get(t, srv.URL+"/game/steam-400")
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("known game: want 200, got %d", resp.StatusCode)
	}
}

func TestExportCSVKeepsFilters(t *testing.T) {
	srv := newServer(t)
	resp := get(t, srv.URL+"/export.csv?q=portal")
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("export: %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/csv") {
		t.Fatalf("content type: %s", ct)
	}
	rows, err := csv.NewReader(resp.Body).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	// header + Portal + Portal 2
	if len(rows) != 3 {
		t.Fatalf("filtered export must have 3 rows, got %d: %v", len(rows), rows)
	}
	if rows[1][1] != "Portal" || rows[2][1] != "Portal 2" {
		t.Fatalf("unexpected rows: %v", rows)
	}
}

func TestFavoritesAddRemove(t *testing.T) {
	srv := newServer(t)

	// 1. Ajout d'un favori via POST
	formValues := url.Values{
		"id":    {"steam-400"},
		"title": {"Portal"},
		"back":  {"/catalog"},
	}
	resp, err := http.PostForm(srv.URL+"/favorites/add", formValues)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther && resp.StatusCode != http.StatusOK {
		t.Fatalf("add favorite: want 303 or 200, got %d", resp.StatusCode)
	}

	// listed
	resp = get(t, srv.URL+"/favorites")
	body := readAll(t, resp)
	if !strings.Contains(body, "Portal") {
		t.Fatal("favorites page must list Portal")
	}

	// 2. Suppression
	removeForm := url.Values{
		"id":   {"steam-400"},
		"back": {"/catalog"},
	}
	respRemove, err := http.PostForm(srv.URL+"/favorites/remove", removeForm)
	if err != nil {
		t.Fatal(err)
	}
	respRemove.Body.Close()

	resp = get(t, srv.URL+"/favorites")
	body = readAll(t, resp)
	if strings.Contains(body, "game/steam-400") {
		t.Fatal("favorites page must not list removed game")
	}
}

func TestSearchOver100CharsReturns400(t *testing.T) {
	srv := newServer(t)
	longTerm := strings.Repeat("a", 101)
	resp := get(t, srv.URL+"/catalog?q="+longTerm)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("search term > 100 chars: want 400, got %d", resp.StatusCode)
	}
}

func TestAPIElements(t *testing.T) {
	srv := newServer(t)

	// Valid API request
	resp := get(t, srv.URL+"/api/elements?q=portal")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/elements: want 200, got %d", resp.StatusCode)
	}
	if !strings.Contains(resp.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("expected application/json, got %s", resp.Header.Get("Content-Type"))
	}
	body := readAll(t, resp)
	if !strings.Contains(body, `"total"`) || !strings.Contains(body, `"elements"`) {
		t.Fatalf("API response missing expected fields: %s", body)
	}

	// Invalid param returns 400 with JSON error body
	badResp := get(t, srv.URL+"/api/elements?page=-1")
	defer badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("GET /api/elements?page=-1: want 400, got %d", badResp.StatusCode)
	}
	badBody := readAll(t, badResp)
	if !strings.Contains(badBody, `"erreur"`) {
		t.Fatalf("expected JSON error body, got: %s", badBody)
	}
}

func TestFavoritesRejectsGET(t *testing.T) {
	srv := newServer(t)
	resp := get(t, srv.URL+"/favorites/add")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest && resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET on POST route must 400, got %d", resp.StatusCode)
	}
}

func TestSecurityHeadersAndLogging(t *testing.T) {
	srv := newServer(t)
	resp := get(t, srv.URL+"/")
	defer resp.Body.Close()
	for _, h := range []string{"X-Content-Type-Options", "Content-Security-Policy", "Referrer-Policy"} {
		if resp.Header.Get(h) == "" {
			t.Fatalf("missing security header %s", h)
		}
	}
}

func TestComparer(t *testing.T) {
	srv := newServer(t)
	// Comparaison par ID
	resp := get(t, srv.URL+"/comparer?a=steam-400&b=steam-620")
	body := readAll(t, resp)
	if !strings.Contains(body, "Portal 2") {
		t.Fatal("comparer must show both games")
	}

	// Comparaison par nom de jeu (titre)
	resp = get(t, srv.URL+"/comparer?a=Portal&b=Portal+2")
	body = readAll(t, resp)
	if !strings.Contains(body, "Portal 2") {
		t.Fatal("comparer must show both games when queried by title")
	}

	// Comparaison par ID numérique sans préfixe (ex: 400 et 620)
	resp = get(t, srv.URL+"/comparer?a=400&b=620")
	body = readAll(t, resp)
	if !strings.Contains(body, "Portal 2") {
		t.Fatal("comparer must show both games when queried by numerical suffix")
	}

	resp = get(t, srv.URL+"/comparer?a=nope&b=steam-620")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("comparer unknown id: want 404, got %d", resp.StatusCode)
	}
}

func TestDiscoveryAndStatistics(t *testing.T) {
	srv := newServer(t)

	// Test route /discovery et alias /decouverte (Bonus M3)
	for _, route := range []string{"/discovery", "/decouverte"} {
		resp := get(t, srv.URL+route)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("%s: %d", route, resp.StatusCode)
		}
	}

	// Test route /statistics et alias /statistiques (Bonus M6)
	for _, route := range []string{"/statistics", "/statistiques"} {
		resp := get(t, srv.URL+route)
		body := readAll(t, resp)
		resp.Body.Close()
		if !strings.Contains(body, "<svg") || !strings.Contains(body, "<polyline") {
			t.Fatalf("%s must embed server-generated SVG and polyline curve", route)
		}
	}
}

// --- helpers ---

func readAll(t *testing.T, resp *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return string(b)
}
