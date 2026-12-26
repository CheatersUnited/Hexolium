package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

type Cheat struct {
	Hotkey string   `json:"hotkey,omitempty"`
	Value  *float64 `json:"value,omitempty"`
}

type Preferences struct {
	Smoke          bool `json:"smoke"`
	SmokeIntensity int  `json:"smokeIntensity"`
	MovingLight    bool `json:"movingLight"`
	Unverified     bool `json:"unverified"`
	Updates        bool `json:"updates"`
}

type Store struct {
	mutex       sync.Mutex
	path        string
	cheats      map[string]Cheat
	preferences Preferences
	choices     Choices
}

type Choices struct {
	Packs            map[string]string   `json:"packs,omitempty"`
	Merged           map[string][]string `json:"merged,omitempty"`
	FavoriteCreators []string            `json:"favoriteCreators,omitempty"`
	FavoriteGames    []string            `json:"favoriteGames,omitempty"`
}

const (
	minimumSmokeIntensity = 25
	maximumSmokeIntensity = 150
)

var defaultPreferences = Preferences{Smoke: true, SmokeIntensity: 100, MovingLight: true, Updates: true}

type document struct {
	Cheats      map[string]Cheat `json:"cheats"`
	Preferences Preferences      `json:"preferences"`
	Choices
}

func Open(path string) (*Store, error) {
	store := &Store{path: path, cheats: map[string]Cheat{}, preferences: defaultPreferences}
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}

	if err != nil {
		return nil, err
	}

	saved := document{Preferences: defaultPreferences}
	if err := json.Unmarshal(content, &saved); err != nil {
		return nil, fmt.Errorf("read settings %s: %w", path, err)
	}

	if saved.Cheats != nil {
		store.cheats = saved.Cheats
	}

	store.preferences = saved.Preferences.limited()
	store.choices = saved.Choices
	return store, nil
}

func (store *Store) Cheat(executable, id string) Cheat {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.cheats[key(executable, id)]
}

func (store *Store) Update(executable, id string, change func(*Cheat)) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	cheat := store.cheats[key(executable, id)]
	change(&cheat)
	store.cheats[key(executable, id)] = cheat
	return store.save()
}

func (store *Store) Preferences() Preferences {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.preferences
}

func (store *Store) SetPreferences(preferences Preferences) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.preferences = preferences.limited()
	return store.save()
}

func (store *Store) Choices() Choices {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return Choices{
		Packs:            maps.Clone(store.choices.Packs),
		Merged:           maps.Clone(store.choices.Merged),
		FavoriteCreators: slices.Clone(store.choices.FavoriteCreators),
		FavoriteGames:    slices.Clone(store.choices.FavoriteGames),
	}
}

func (store *Store) SelectPacks(executable, packID string, merged []string) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if store.choices.Packs == nil {
		store.choices.Packs = map[string]string{}
	}

	if store.choices.Merged == nil {
		store.choices.Merged = map[string][]string{}
	}

	name := strings.ToLower(executable)
	store.choices.Packs[name] = packID
	delete(store.choices.Merged, name)
	if len(merged) > 0 {
		store.choices.Merged[name] = slices.Clone(merged)
	}

	return store.save()
}

func (store *Store) SetFavoriteCreator(id string, favorite bool) error {
	return store.setFavorite(&store.choices.FavoriteCreators, id, favorite)
}

func (store *Store) SetFavoriteGame(key string, favorite bool) error {
	return store.setFavorite(&store.choices.FavoriteGames, key, favorite)
}

func (store *Store) setFavorite(favorites *[]string, id string, favorite bool) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	*favorites = slices.DeleteFunc(*favorites, func(existing string) bool { return existing == id })
	if favorite {
		*favorites = append(*favorites, id)
	}

	return store.save()
}

func (preferences Preferences) limited() Preferences {
	preferences.SmokeIntensity = min(max(preferences.SmokeIntensity, minimumSmokeIntensity), maximumSmokeIntensity)
	return preferences
}

func (store *Store) save() error {
	content, err := json.MarshalIndent(document{Cheats: store.cheats, Preferences: store.preferences, Choices: store.choices}, "", "  ")
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(store.path), 0o755); err != nil {
		return err
	}

	temporary := store.path + ".new"
	if err := os.WriteFile(temporary, content, 0o644); err != nil {
		return err
	}

	return os.Rename(temporary, store.path)
}

func key(executable, id string) string {
	return strings.ToLower(executable) + "/" + id
}
