// Package services wires catalog sources, aggregation and fallback into
// one snapshot provider used by every handler.
package services

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"datadex/internal/api"
	"datadex/internal/catalog"
	"datadex/internal/models"
	"datadex/internal/storage"
)

type Services struct {
	Client    *api.Client
	Cache     *catalog.Cache
	Favorites *storage.Favorites

	// lastErr records the most recent aggregate failure (any source).
	// Guarded by mu; read via LastErr when the catalog is empty so
	// handlers can pick 502 vs 504.
	mu      sync.Mutex
	lastErr error
}

// New builds the service graph. apiKey is read once here; it is only used
// for key-gated Steam endpoints and never logged or embedded in pages.
func New(timeout time.Duration, favoritesPath, fallbackPath string) *Services {
	client := api.NewClient(timeout)
	s := &Services{
		Client:    client,
		Favorites: storage.NewFavorites(favoritesPath),
	}
	s.Cache = catalog.NewCache(5*time.Minute, s.aggregate)
	if err := s.Favorites.Load(); err != nil {
		log.Printf("favorites: could not load %s: %v", favoritesPath, err)
	}
	return s
}

// aggregate pulls every source concurrently and merges the results.
// Individual source failures are logged and skipped: one dead API never
// takes the catalog down.
func (s *Services) aggregate(ctx context.Context) []models.Game {
	type result struct {
		name  string
		games []models.Game
		err   error
	}
	results := make([]result, 3)

	var wg sync.WaitGroup
	wg.Add(3)

	go func() {
		defer wg.Done()
		games, err := s.fetchFreeToGame(ctx)
		results[0] = result{"freetogame", games, err}
		if err != nil {
			log.Printf("aggregate: freetogame failed: %v", err)
		}
	}()

	go func() {
		defer wg.Done()
		games, err := s.fetchCheapShark(ctx)
		results[1] = result{"cheapshark", games, err}
		if err != nil {
			log.Printf("aggregate: cheapshark failed: %v", err)
		}
	}()

	go func() {
		defer wg.Done()
		games, err := s.fetchSteam(ctx)
		results[2] = result{"steam", games, err}
		if err != nil {
			log.Printf("aggregate: steam failed: %v", err)
		}
	}()

	// Attente simple et propre de la fin des 3 goroutines
	wg.Wait()

	// Deterministic order: freetogame, steam, cheapshark (identity rank).
	ordered := [][]models.Game{results[0].games, results[2].games, results[1].games}
	out := catalog.Aggregate(ordered...)
	if len(out) == 0 {
		// Every source failed or returned nothing: record why so an empty
		// catalog can be reported as 502 (broken) or 504 (too slow).
		var firstErr error
		for _, r := range results {
			if r.err != nil {
				firstErr = r.err
				break
			}
		}
		switch {
		case firstErr != nil:
			s.RecordError(firstErr) // preserves per-source 502 vs 504 nature
		case ctx.Err() != nil:
			s.RecordError(&api.Error{Source: "aggregate", Err: ctx.Err()})
		default:
			s.RecordError(&api.Error{Source: "aggregate", Err: errors.New("all sources returned no games")})
		}
	}
	return out
}

func (s *Services) fetchFreeToGame(ctx context.Context) ([]models.Game, error) {
	raw, err := s.Client.FetchFreeToGame(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.Game, 0, len(raw))
	for _, r := range raw {
		out = append(out, api.ConvertFreeToGame(r))
	}
	return out, nil
}

func (s *Services) fetchCheapShark(ctx context.Context) ([]models.Game, error) {
	stores, err := s.Client.FetchCheapSharkStores(ctx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, st := range stores {
		names[st.StoreID] = st.StoreName
	}
	// Several pages: one 60-deal page misses most of the store. The default
	// /deals listing covers ~960 deals and omits titles with no active deal
	// row (ULTRAKILL, for instance, only surfaces via title search), so a
	// few genre/title probes supplement the paged listing.
	probes := []string{"ultra", "ultrakill", "hell", "demon", "soul", "rogue", "cyber"}
	var deals []api.CSDeal
	seen := map[string]bool{}
	fetch := func(batch []api.CSDeal) {
		for _, d := range batch {
			if !seen[d.DealID] {
				seen[d.DealID] = true
				deals = append(deals, d)
			}
		}
	}
	for page := 0; page < 5; page++ {
		batch, err := s.Client.FetchCheapSharkPage(ctx, 60, page)
		if err != nil {
			return nil, err
		}
		if len(batch) == 0 {
			break
		}
		fetch(batch)
	}
	for _, term := range probes {
		batch, err := s.Client.FetchCheapSharkTitle(ctx, term, 10)
		if err != nil {
			return nil, err
		}
		fetch(batch)
	}
	out := make([]models.Game, 0, len(deals))
	for _, d := range deals {
		out = append(out, api.ConvertCheapShark(d, names[d.StoreID]))
	}
	return out, nil
}

// steamSeedTerms broadens the keyless search beyond one term so the catalog
// covers more than a single result page. Popular games missed by the seed
// (e.g. ULTRAKILL) are still reachable: CheapShark covers the long tail.
var steamSeedTerms = []string{
	"popular", "action", "adventure", "rpg", "strategy", "simulation",
	"space", "multiplayer", "horror", "puzzle", "indie", "shooter",
	"hell", "demon", "retro", "fps",
}

func (s *Services) fetchSteam(ctx context.Context) ([]models.Game, error) {
	type termResult struct {
		items []api.SteamSearchItem
		err   error
	}
	// Terms in parallel: sequential requests blew the warm deadline.
	results := make([]termResult, len(steamSeedTerms))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4) // max 4 concurrent requests
	for i, term := range steamSeedTerms {
		wg.Add(1)
		go func(i int, term string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			items, err := s.Client.FetchSteamApps(ctx, term, 25)
			results[i] = termResult{items, err}
		}(i, term)
	}
	wg.Wait()

	var all []api.SteamSearchItem
	seen := map[int64]bool{}
	for _, r := range results {
		if r.err != nil {
			return nil, r.err // any term failure aborts; snapshot falls back
		}
		for _, it := range r.items {
			if !seen[it.ID] {
				seen[it.ID] = true
				all = append(all, it)
			}
		}
	}
	// Enrichment in parallel (4 at a time), bounded by the remaining ctx
	// budget: a sequential loop here meant 200 x 15s worst case = the
	// infamous "30 minutes to boot". A failed detail call just skips it.
	out := make([]models.Game, len(all))
	wg = sync.WaitGroup{}
	sem2 := make(chan struct{}, 4)
	for i, it := range all {
		wg.Add(1)
		go func(i int, it api.SteamSearchItem) {
			defer wg.Done()
			select {
			case sem2 <- struct{}{}:
				defer func() { <-sem2 }()
			case <-ctx.Done(): // out of time: leave un-enriched
				return
			}
			g := api.ConvertSteamSearch(it)
			if details, err := s.Client.FetchSteamAppDetails(ctx, it.ID); err == nil {
				api.EnrichSteamApp(&g, details)
			}
			out[i] = g
		}(i, it)
	}
	wg.Wait()

	games := out[:0]
	for _, g := range out {
		if g.ID != "" {
			games = append(games, g)
		}
	}
	return games, nil
}

// Snapshot returns the aggregated catalog, falling back to the seeded file
// when every external source failed. lastErr carries the most recent
// aggregate failure so handlers can distinguish 502 (broken) from 504
// (timed out) when the catalog is empty.
func (s *Services) Snapshot(ctx context.Context, fallbackPath string) ([]models.Game, error) {
	games := s.Cache.Get(ctx)
	if len(games) > 0 {
		s.mu.Lock()
		s.lastErr = nil
		s.mu.Unlock()
		return games, nil
	}
	s.mu.Lock()
	err := s.lastErr
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if fb := storage.LoadFallback(fallbackPath); len(fb) > 0 {
		return fb, nil
	}
	return games, nil
}

// RecordError stores the latest aggregate failure (thread-safe).
func (s *Services) RecordError(err error) {
	s.mu.Lock()
	s.lastErr = err
	s.mu.Unlock()
}

// ByID finds one game in the snapshot; ok=false means HTTP 404.
func ByID(games []models.Game, id string) (models.Game, bool) {
	for _, g := range games {
		if g.ID == id {
			return g, true
		}
	}
	return models.Game{}, false
}
