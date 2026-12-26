package settings

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSettingsSurviveReopening(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "settings.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := store.Update("Game.exe", "ammo", func(cheat *Cheat) { cheat.Hotkey = "F5" }); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	if cheat := reopened.Cheat("game.EXE", "ammo"); cheat.Hotkey != "F5" || cheat.Value != nil {
		t.Fatalf("unexpected settings %+v", cheat)
	}
}

func TestPreferencesKeepDefaultsForOlderFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"cheats":{"game.exe/ammo":{"hotkey":"F5"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	if store.Preferences() != defaultPreferences {
		t.Fatalf("unexpected defaults %+v", store.Preferences())
	}

	if err := store.SetPreferences(Preferences{SmokeIntensity: 900}); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	if reopened.Preferences() != (Preferences{SmokeIntensity: maximumSmokeIntensity}) || reopened.Cheat("game.exe", "ammo").Hotkey != "F5" {
		t.Fatalf("unexpected settings %+v", reopened.Preferences())
	}
}

func TestChoicesSurviveReopening(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	err = errors.Join(
		store.SelectPacks("Game.exe", "pack", []string{"other"}),
		store.SetFavoriteCreator("alice", true),
		store.SetFavoriteCreator("bob", true),
		store.SetFavoriteCreator("alice", false),
		store.SetFavoriteGame("7", true),
	)
	if err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	expected := Choices{Packs: map[string]string{"game.exe": "pack"}, Merged: map[string][]string{"game.exe": {"other"}}, FavoriteCreators: []string{"bob"}, FavoriteGames: []string{"7"}}
	if choices := reopened.Choices(); !reflect.DeepEqual(choices, expected) {
		t.Fatalf("unexpected choices %+v", choices)
	}
}
