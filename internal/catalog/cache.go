package catalog

// Cache keeps the aggregated catalog in memory and refreshes it in the
// background so a slow upstream never blocks a page render. A TTL-guarded
// snapshot avoids hammering the APIs; the previous snapshot survives
// refresh failures.

import (
	"context"
	"log"
	"sync"
	"time"

	"datadex/internal/models"
)

type Cache struct {
	mu        sync.Mutex
	games     []models.Game
	fetchedAt time.Time
	ttl       time.Duration

	refresh   func(ctx context.Context) []models.Game
	onRefresh func(games []models.Game) // optionnel : déclenché après rafraîchissement réussi
}

func NewCache(ttl time.Duration, refresh func(ctx context.Context) []models.Game) *Cache {
	return &Cache{ttl: ttl, refresh: refresh}
}

// SetOnRefresh enregistre un callback appelé après chaque rafraîchissement réussi.
func (c *Cache) SetOnRefresh(fn func([]models.Game)) { c.onRefresh = fn }

// Get renvoie la liste en mémoire si elle a moins de ttl, sinon rafraîchit.
func (c *Cache) Get(ctx context.Context) []models.Game {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Si les données sont encore fraîches, on les renvoie tout de suite
	if c.games != nil && time.Since(c.fetchedAt) < c.ttl {
		return c.games
	}

	updated := c.refresh(ctx)
	if updated != nil {
		c.games = updated
		c.fetchedAt = time.Now()
		if c.onRefresh != nil {
			c.onRefresh(updated)
		}
		return updated
	}

	// En cas d'échec du refresh, on conserve les anciennes données sans paniquer
	if c.games == nil {
		return []models.Game{}
	}
	return c.games
}

// Refresh force un rechargement des données.
func (c *Cache) Refresh(ctx context.Context) []models.Game {
	c.mu.Lock()
	defer c.mu.Unlock()

	updated := c.refresh(ctx)
	if updated != nil {
		c.games = updated
		c.fetchedAt = time.Now()
		if c.onRefresh != nil {
			c.onRefresh(updated)
		}
	}
	return c.games
}

// Size retourne le nombre d'éléments dans le cache.
func (c *Cache) Size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.games)
}

// Seed installs a snapshot directly (tests, fallback restore).
func (c *Cache) Seed(games []models.Game) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.games = games
	c.fetchedAt = time.Now()
}

// Warm primes the cache at startup and logs the outcome.
func (c *Cache) Warm(ctx context.Context, fallback func() []models.Game) {
	games := c.Refresh(ctx)
	if len(games) == 0 {
		log.Printf("catalog: external APIs unavailable, activating fallback catalog (%d games)", len(fallback()))
	}
}
