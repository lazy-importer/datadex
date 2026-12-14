// Package storage persists favorites in a JSON file.
package storage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Favorites is the file-backed store. One mutex guards read-modify-write
// cycles; every save rewrites the whole file atomically (tmp + rename).
type Favorites struct {
	mu    sync.Mutex
	path  string
	items map[string]favEntry
}

type favEntry struct {
	GameID string `json:"game_id"`
	Title  string `json:"title"`
}

func NewFavorites(path string) *Favorites {
	return &Favorites{path: path, items: map[string]favEntry{}}
}

// Load reads the favorites file. Missing file = empty store (not an error);
// corrupt file = empty store + error so the caller can log it.
func (f *Favorites) Load() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, err := os.ReadFile(f.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var ids []string
	if err := json.Unmarshal(data, &ids); err != nil {
		// Corrupt file: start clean rather than crash the server.
		f.items = map[string]favEntry{}
		return err
	}
	f.items = map[string]favEntry{}
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" {
			f.items[id] = favEntry{GameID: id}
		}
	}
	return nil
}

// saveLocked writes the file atomically. Caller must hold f.mu.
func (f *Favorites) saveLocked() error {
	ids := make([]string, 0, len(f.items))
	for id := range f.items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	data, err := json.MarshalIndent(ids, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
		return err
	}
	tmp := f.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, f.path)
}

// Add registers a favorite; idempotent. Returns false when id is empty.
func (f *Favorites) Add(id, title string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.items[id] = favEntry{GameID: id, Title: title}
	return f.saveLocked() == nil
}

// Remove deletes a favorite; idempotent.
func (f *Favorites) Remove(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.items, id)
	return f.saveLocked() == nil
}

// Has reports whether id is a favorite.
func (f *Favorites) Has(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.items[id]
	return ok
}

// List returns all favorite game IDs, sorted for stable display.
func (f *Favorites) List() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	ids := make([]string, 0, len(f.items))
	for id := range f.items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
