package menu

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstall(t *testing.T) {
	user, system := t.TempDir(), t.TempDir()
	t.Setenv("XDG_DATA_HOME", user)
	t.Setenv("XDG_DATA_DIRS", system)
	t.Setenv("APPIMAGE", "")
	path := filepath.Join(user, "applications", entryName)
	for _, executable := range []string{"/opt/old/hexolium", `/opt/100% "my" games/hexolium`} {
		if err := Install(executable, []byte("icon")); err != nil {
			t.Fatal(err)
		}
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(content), `Exec="/opt/100%% \\"my\\" games/hexolium"`+"\n") {
		t.Fatalf("unexpected entry\n%s", content)
	}

	icon := filepath.Join(user, "icons", "hicolor", "256x256", "apps", Identifier+".png")
	if _, err := os.Stat(icon); err != nil || !strings.Contains(string(content), "Icon="+icon+"\n") {
		t.Fatal("the icon is missing")
	}
}

func TestInstallRespectsPackages(t *testing.T) {
	user, system := t.TempDir(), t.TempDir()
	t.Setenv("XDG_DATA_HOME", user)
	t.Setenv("XDG_DATA_DIRS", system)
	if err := write(filepath.Join(system, "applications", entryName), nil); err != nil {
		t.Fatal(err)
	}

	if err := Install("/usr/bin/hexolium", nil); err != nil {
		t.Fatal(err)
	}

	if entries, _ := os.ReadDir(user); len(entries) != 0 {
		t.Fatalf("unexpected files %v", entries)
	}
}
