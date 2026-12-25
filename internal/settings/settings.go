package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
}

type Store struct {
	mutex       sync.Mutex
	path        string
	cheats      map[string]Cheat
	preferences Preferences
}

const (
	minimumSmokeIntensity = 25
	maximumSmokeIntensity = 150
)

var defaultPreferences = Preferences{Smoke: true, SmokeIntensity: 100, MovingLight: true}

type document struct {
	Cheats      map[string]Cheat `json:"cheats"`
	Preferences Preferences      `json:"preferences"`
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

func (preferences Preferences) limited() Preferences {
	preferences.SmokeIntensity = min(max(preferences.SmokeIntensity, minimumSmokeIntensity), maximumSmokeIntensity)
	return preferences
}

func (store *Store) save() error {
	content, err := json.MarshalIndent(document{Cheats: store.cheats, Preferences: store.preferences}, "", "  ")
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
