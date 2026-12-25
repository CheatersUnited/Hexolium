package steam

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestInstalledReadsAllLibrariesAndSkipsTools(t *testing.T) {
	root, second := t.TempDir(), t.TempDir()
	write(t, filepath.Join(root, "steamapps", "libraryfolders.vdf"), "\"libraryfolders\"\n{\n\t\"1\"\n\t{\n\t\t\"path\"\t\t\""+second+"\"\n\t}\n}")
	write(t, filepath.Join(root, "steamapps", "appmanifest_1.acf"), "\"AppState\"\n{\n\t\"appid\"\t\"1\"\n\t\"name\"\t\"zeta \\\"Z\\\"\"\n\t\"installdir\"\t\"Zeta\"\n}")
	write(t, filepath.Join(root, "steamapps", "appmanifest_2.acf"), "\"AppState\"\n{\n\t\"appid\"\t\"2\"\n\t\"name\"\t\"Proton 10.0\"\n}")
	write(t, filepath.Join(second, "steamapps", "appmanifest_3.acf"), "\"AppState\"\n{\n\t\"appid\"\t\"3\"\n\t\"name\"\t\"Alpha\"\n\t\"installdir\"\t\"Alpha\"\n}")
	games := Installed(root)
	if len(games) != 2 || games[0].Name != "Alpha" || games[1].Name != `zeta "Z"` {
		t.Fatalf("unexpected games %+v", games)
	}

	if games[0].Directory != filepath.Join(second, "steamapps", "common", "Alpha") {
		t.Fatalf("unexpected directory %s", games[0].Directory)
	}
}

func TestArtworkPathSupportsNestedCaches(t *testing.T) {
	root := t.TempDir()
	expected := filepath.Join(root, "appcache", "librarycache", "7", "abc", "library_hero.jpg")
	write(t, expected, "image")
	if path, ok := ArtworkPath(root, 7, Hero); !ok || path != expected {
		t.Fatalf("unexpected path %q", path)
	}

	if _, ok := ArtworkPath(root, 7, Cover); ok {
		t.Fatal("missing artwork was reported as available")
	}
}
