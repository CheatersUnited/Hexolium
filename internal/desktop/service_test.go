package desktop

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/donation"
	"github.com/CheatersUnited/Hexolium/exchange"
	"github.com/CheatersUnited/Hexolium/internal/catalog"
	"github.com/CheatersUnited/Hexolium/internal/settings"
	"github.com/CheatersUnited/Hexolium/internal/trainer"
)

type fakeHotkeys map[string]func()

func (hotkeys fakeHotkeys) Register(accelerator string, callback func()) error {
	hotkeys[accelerator] = callback
	return nil
}

func (hotkeys fakeHotkeys) UnregisterAll() error {
	clear(hotkeys)
	return nil
}

func newTestService(t *testing.T) (*Service, fakeHotkeys) {
	t.Helper()
	store, err := settings.Open(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}

	hotkeys := fakeHotkeys{}
	service := NewService(Dependencies{
		Settings:     store,
		Hotkeys:      hotkeys,
		OpenURL:      func(address string) error { return errors.New(address) },
		Report:       func(message string) { t.Error(message) },
		GamesChanged: func() {},
	})

	Connect(service, trainer.New(trainer.Options{Changed: func(trainer.Session) {}}))
	publish(service)
	return service, hotkeys
}

func publish(service *Service, packs ...catalog.Pack) {
	maximum := 10.0
	example := catalog.Pack{ID: "example", Origin: catalog.Online, Verified: true, Definition: definition.Definition{
		Game: definition.Game{Name: "Example", Executable: "example.exe"},
		Cheats: []definition.Cheat{
			{ID: "health", Name: "Health", Value: &definition.Value{Type: definition.Int32, Mode: definition.Freeze, Default: 5, Maximum: &maximum}},
			{ID: "damage", Name: "No damage", Patch: &definition.Patch{}},
		},
	}}
	SetOnlinePacks(service, append([]catalog.Pack{example}, packs...))
}

func TestHotkeysAreOnlyActiveWhileConnected(t *testing.T) {
	service, hotkeys := newTestService(t)
	for _, id := range []string{"health", "damage"} {
		if err := service.SetHotkey("example.exe", id, "F5"); err != nil {
			t.Fatal(err)
		}
	}

	if len(hotkeys) != 0 {
		t.Fatal("hotkeys are registered without a game")
	}

	cheats := service.Games()[0].Cheats
	if cheats[0].Hotkey != "" || cheats[1].Hotkey != "F5" {
		t.Fatalf("hotkey was not moved: %+v", cheats)
	}

	SessionChanged(service, trainer.Session{Phase: trainer.Connected, Executable: "example.exe"})
	if len(hotkeys) != 1 {
		t.Fatal("hotkey was not registered")
	}

	SessionChanged(service, trainer.Session{Phase: trainer.Idle})
	if len(hotkeys) != 0 {
		t.Fatal("hotkey was not released")
	}
}

func TestValuesAreValidatedAndSaved(t *testing.T) {
	service, _ := newTestService(t)
	if err := service.SetValue("example.exe", "health", 11); err == nil {
		t.Fatal("expected a value above the maximum to be refused")
	}

	if err := service.SetValue("example.exe", "health", 8); err != nil {
		t.Fatal(err)
	}

	if value := service.Games()[0].Cheats[0].Value; value.Current != 8 || value.Default != 5 {
		t.Fatalf("unexpected value %+v", value)
	}
}

func TestArtworkMiddlewareOnlyServesKnownFiles(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "appcache", "librarycache", "7")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(directory, "library_capsule.jpg"), []byte("image"), 0o644); err != nil {
		t.Fatal(err)
	}

	handler := ArtworkMiddleware(root)(http.NotFoundHandler())
	for path, expected := range map[string]int{
		"/artwork/7/cover": http.StatusOK, "/artwork/7/hero": http.StatusNotFound, "/artwork/../cover": http.StatusNotFound,
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != expected {
			t.Errorf("%s answered %d", path, recorder.Code)
		}
	}
}

func TestChoosingACreator(t *testing.T) {
	service, _ := newTestService(t)
	links := []donation.Link{{Provider: "patreon", Handle: "alice"}, {Provider: "patreon", Handle: "../evil"}, {Provider: "bank", Handle: "alice"}}
	publish(service, catalog.Pack{
		ID: "pack", Origin: catalog.Online, Verified: true, Creator: exchange.Creator{ID: "alice", Name: "Alice", Donations: links},
		Definition: definition.Definition{Game: definition.Game{Name: "Example", Executable: "Example.exe"}, Cheats: []definition.Cheat{{ID: "health", Patch: &definition.Patch{}}}},
	})

	if err := service.SetHotkey("example.exe", "health", "F5"); err != nil {
		t.Fatal(err)
	}

	game := service.Games()[0]
	if len(service.Games()) != 1 || len(game.Packs) != 2 || game.PackIDs[0] != "example" || len(game.Packs[1].Donations) != 1 {
		t.Fatalf("unexpected game %+v", game)
	}

	if err := service.SetFavoriteCreator("alice", true); err != nil {
		t.Fatal(err)
	}

	if game := service.Games()[0]; game.PackIDs[0] != "pack" || game.Cheats[0].Hotkey != "" {
		t.Fatalf("the favorite creator was not chosen or shares settings: %+v", game)
	}

	if err := service.SelectPacks("example.exe", []string{"example"}); err != nil {
		t.Fatal(err)
	}

	if game := service.Games()[0]; game.PackIDs[0] != "example" || game.Cheats[0].Hotkey != "F5" {
		t.Fatalf("the own choice was not respected: %+v", game)
	}

	if err := service.SelectPacks("example.exe", []string{"unknown"}); err == nil {
		t.Fatal("an unknown pack was chosen")
	}

	if err := service.OpenDonation("pack", "patreon"); err == nil || err.Error() != "https://patreon.com/alice" {
		t.Fatalf("unexpected donation page %v", err)
	}
}

func TestUnverifiedCheatsAreHiddenUntilAllowed(t *testing.T) {
	service, _ := newTestService(t)
	publish(service, catalog.Pack{ID: "pack", Origin: catalog.Online, Definition: definition.Definition{Game: definition.Game{Name: "Example", Executable: "example.exe"}}})
	if game := service.Games()[0]; len(game.Packs) != 1 || game.Hidden != 1 {
		t.Fatalf("unverified cheats are visible: %+v", game)
	}

	preferences := service.Preferences()
	preferences.Unverified = true
	if err := service.SetPreferences(preferences); err != nil {
		t.Fatal(err)
	}

	if game := service.Games()[0]; len(game.Packs) != 2 || game.Hidden != 0 || game.PackIDs[0] != "example" || game.Packs[1].Verified {
		t.Fatalf("unexpected game %+v", game)
	}
}

func TestEditedGameIsLeftToTheWorkshop(t *testing.T) {
	service, _ := newTestService(t)
	SetEditing(service, "EXAMPLE.exe")
	if definitions := Definitions(service); len(definitions) != 0 {
		t.Fatalf("the trainer still uses %+v", definitions)
	}

	SetEditing(service, "")
	if definitions := Definitions(service); len(definitions) != 1 {
		t.Fatalf("the trainer uses %+v", definitions)
	}
}

func TestMergingCreators(t *testing.T) {
	service, hotkeys := newTestService(t)
	online := []catalog.Pack{{
		ID: "pack", Origin: catalog.Online, Verified: true, Creator: exchange.Creator{ID: "alice", Name: "Alice"},
		Definition: definition.Definition{Game: definition.Game{Name: "Example", Executable: "example.exe"}, Cheats: []definition.Cheat{
			{ID: "health", Name: "Infinite ammo", Patch: &definition.Patch{}}, {ID: "god", Name: "no DAMAGE", Patch: &definition.Patch{}},
		}},
	}}
	publish(service, online...)
	if err := service.SetHotkey("example.exe", "damage", "F5"); err != nil {
		t.Fatal(err)
	}

	if err := service.SelectPacks("example.exe", []string{"pack"}); err != nil {
		t.Fatal(err)
	}

	if err := service.SetHotkey("example.exe", "health", "F5"); err != nil {
		t.Fatal(err)
	}

	for _, invalid := range [][]string{nil, {"pack", "pack"}, {"pack", "unknown"}} {
		if err := service.SelectPacks("example.exe", invalid); err == nil {
			t.Fatalf("%v was accepted", invalid)
		}
	}

	if err := service.SelectPacks("example.exe", []string{"example", "pack"}); err != nil {
		t.Fatal(err)
	}

	game := service.Games()[0]
	if len(game.Cheats) != 3 || game.Cheats[2].ID != "health-2" || game.Cheats[2].Creator != "Alice" || len(game.LeftOut) != 1 || len(Definitions(service)[0].Cheats) != 3 {
		t.Fatalf("unexpected merge %+v", game)
	}

	if game.Cheats[1].Hotkey != "F5" || game.Cheats[2].Hotkey != "" {
		t.Fatalf("a hotkey is used twice: %+v", game.Cheats)
	}

	if err := service.SetHotkey("example.exe", "health-2", "F6"); err != nil {
		t.Fatal(err)
	}

	SessionChanged(service, trainer.Session{Phase: trainer.Connected, Executable: "example.exe"})
	if len(hotkeys) != 2 {
		t.Fatalf("unexpected hotkeys %v", hotkeys)
	}

	if err := service.SelectPacks("example.exe", []string{"pack", "example"}); err != nil {
		t.Fatal(err)
	}

	if game := service.Games()[0]; game.Cheats[0].Hotkey != "F6" || game.LeftOut[0].Name != "No damage" {
		t.Fatalf("the settings did not follow the cheat: %+v", game)
	}

	publish(service)
	if game := service.Games()[0]; len(game.PackIDs) != 1 || len(game.Cheats) != 2 || len(game.LeftOut) != 0 {
		t.Fatalf("a removed creator is still used: %+v", game)
	}
}

func TestOnlyTheInstalledVersionIsShown(t *testing.T) {
	service, _ := newTestService(t)
	service.steamRoot = t.TempDir()
	game := filepath.Join(service.steamRoot, "steamapps", "common", "Both", "bin")
	if err := os.MkdirAll(game, 0o755); err != nil {
		t.Fatal(err)
	}

	manifest := "\"AppState\"\n{\n\t\"appid\"\t\"7\"\n\t\"name\"\t\"Both\"\n\t\"installdir\"\t\"Both\"\n\t\"buildid\"\t\"%d\"\n}"
	install := func(executable string, build int) {
		t.Helper()
		err := errors.Join(
			os.WriteFile(filepath.Join(game, executable), nil, 0o755),
			os.WriteFile(filepath.Join(service.steamRoot, "steamapps", "appmanifest_7.acf"), fmt.Appendf(nil, manifest, build), 0o644),
		)
		if err != nil {
			t.Fatal(err)
		}
	}

	add := func(executable string) {
		service.online = append(service.online, catalog.Pack{ID: executable, Origin: catalog.Online, Verified: true, Definition: definition.Definition{
			Game:   definition.Game{Name: "Both", Executable: executable, SteamAppID: 7},
			Cheats: []definition.Cheat{{ID: "damage", Name: "No damage", Patch: &definition.Patch{}}},
		}})
	}

	shown := func() []Game {
		return slices.DeleteFunc(service.Games(), func(game Game) bool { return game.AppID != 7 })
	}

	add("both.exe")
	install("both.x86_64", 1)
	if games := shown(); len(games) != 1 || !games[0].OtherVersion || !games[0].Installed {
		t.Fatalf("unexpected games %+v", games)
	}

	add("both.x86_64")
	if games := shown(); len(games) != 1 || games[0].OtherVersion || games[0].Executable != "both.x86_64" {
		t.Fatalf("unexpected games %+v", games)
	}

	install("both.exe", 2)
	if games := shown(); len(games) != 2 {
		t.Fatalf("unexpected games %+v", games)
	}
}
