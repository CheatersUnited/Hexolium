package desktop

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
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

	maximum := 10.0
	hotkeys := fakeHotkeys{}
	service := NewService(Dependencies{
		Definitions: []definition.Definition{{
			Game: definition.Game{Name: "Example", Executable: "example.exe"},
			Cheats: []definition.Cheat{
				{ID: "health", Value: &definition.Value{Type: definition.Int32, Mode: definition.Freeze, Default: 5, Maximum: &maximum}},
				{ID: "damage", Patch: &definition.Patch{}},
			},
		}},
		Settings: store,
		Hotkeys:  hotkeys,
		Report:   func(message string) { t.Error(message) },
	})

	Connect(service, trainer.New(trainer.Options{Changed: func(trainer.Session) {}}))
	return service, hotkeys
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
