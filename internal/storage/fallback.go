package storage

// FallbackGames loads data/fallback_games.json  a runtime snapshot of the
// unified catalog, rewritten from live API data after every successful
// refresh. Runtime state, never shipped in the repository.

import (
	"encoding/json"
	"errors"
	"os"

	"datadex/internal/models"
)

// SaveFallback writes games to the fallback file (tests, reseeding).
func SaveFallback(path string, games []models.Game) error {
	data, err := json.MarshalIndent(games, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// LoadFallback reads the fallback catalog. Missing or corrupt file yields
// an empty slice: the site still runs, just with an empty catalog.
func LoadFallback(path string) []models.Game {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return nil
	}
	var games []models.Game
	if json.Unmarshal(data, &games) != nil {
		return nil
	}
	for i := range games {
		games[i].NormalizedTitle = games[i].Title
	}
	return games
}
