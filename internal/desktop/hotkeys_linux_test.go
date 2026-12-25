package desktop

import (
	"os"
	"testing"
)

type sessionHotkeys struct {
	fakeHotkeys
	session string
}

func (hotkeys *sessionHotkeys) Register(string, func()) error {
	hotkeys.session = os.Getenv(sessionVariable)
	return nil
}

func TestGameHotkeysUseX11AndRestoreTheSession(t *testing.T) {
	t.Setenv("DISPLAY", ":0")
	t.Setenv(sessionVariable, "wayland")
	recorder := &sessionHotkeys{}
	if err := GameHotkeys(recorder).Register("F5", nil); err != nil {
		t.Fatal(err)
	}

	if recorder.session != "x11" || os.Getenv(sessionVariable) != "wayland" {
		t.Fatalf("unexpected sessions %q and %q", recorder.session, os.Getenv(sessionVariable))
	}
}
