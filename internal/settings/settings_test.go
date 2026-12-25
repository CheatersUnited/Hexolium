package settings

import (
	"os"
	"path/filepath"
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
