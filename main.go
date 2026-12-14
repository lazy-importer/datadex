// Command datadex serves the DataDex website.
package main

import (
	"context"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"datadex/internal/handlers"
	"datadex/internal/models"
	"datadex/internal/services"
	"datadex/internal/storage"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	root, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}

	// Logs go to stderr and to data/datadex.log.
	logPath := filepath.Join(root, "data", "datadex.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		log.Fatalf("data dir: %v", err)
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		log.Fatalf("log file: %v", err)
	}
	defer logFile.Close()
	log.SetOutput(io.MultiWriter(os.Stderr, logFile))

	tmpl := template.New("").Funcs(handlers.TemplateFuncs())
	for _, pattern := range []string{"templates/layouts/*.tmpl", "templates/components/*.tmpl", "templates/pages/*.tmpl"} {
		tmpl, err = tmpl.ParseGlob(pattern)
		if err != nil {
			log.Fatalf("templates %s: %v", pattern, err)
		}
	}

	svc := services.New(15*time.Second,
		filepath.Join(root, "data", "favorites.json"),
		filepath.Join(root, "data", "fallback_games.json"))

	// Keep the offline fallback fresh: after every successful cache refresh
	// (at most one per 5-minute TTL), rewrite data/fallback_games.json from
	// the live snapshot. Never runs per-request; runs only when the APIs
	// answered. A failed write never takes the site down.
	fallbackPath := filepath.Join(root, "data", "fallback_games.json")
	svc.Cache.SetOnRefresh(func(games []models.Game) {
		if err := storage.SaveFallback(fallbackPath, games); err != nil {
			log.Printf("fallback: could not persist snapshot: %v", err)
		}
	})

	pages := handlers.NewPages(svc, filepath.Join(root, "data", "fallback_games.json"), tmpl)

	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir(filepath.Join(root, "static")))))

	mux.HandleFunc("GET /{$}", pages.Home)
	mux.HandleFunc("GET /catalog", pages.Catalog)
	mux.HandleFunc("GET /search", pages.Catalog) // alias search page (DataDex FT1)
	mux.HandleFunc("GET /game/", pages.Game)
	mux.HandleFunc("GET /favorites", pages.Favorites)
	mux.HandleFunc("POST /favorites/add", pages.FavAdd)
	mux.HandleFunc("POST /favorites/remove", pages.FavRemove)
	mux.HandleFunc("GET /discovery", pages.Discovery)
	mux.HandleFunc("GET /decouverte", pages.Discovery) // Bonus M3 : alias français
	mux.HandleFunc("GET /statistics", pages.Statistics)
	mux.HandleFunc("GET /statistiques", pages.Statistics) // Bonus M6 : alias français
	mux.HandleFunc("GET /export.csv", pages.ExportCSV)
	mux.HandleFunc("GET /comparer", pages.Comparer)
	mux.HandleFunc("GET /about", pages.About)
	mux.HandleFunc("GET /api/elements", pages.APIElements) // Bonus M8 : API publique

	// Unknown routes get the styled 404 page.
	mux.HandleFunc("/", pages.NotFound)

	// Warm the catalog in the background: the port opens immediately and
	// the first pages are served from the local fallback while the APIs
	// load. (Before, Warm ran BEFORE ListenAndServe: with Steam details
	// re-fetched sequentially for ~200 apps at 15s timeout each, startup
	// could take tens of minutes with no log line.)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		svc.Cache.Warm(ctx, func() []models.Game { return nil })
		log.Printf("catalog warm-up done (%d games)", svc.Cache.Size())
	}()

	log.Printf("DataDex listening on http://localhost:%s", port)
	handler := pages.Middleware(mux)

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: handler,
	}

	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
