package settings

import (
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
