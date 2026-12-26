//go:build !windows

package companion

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExtractReplacesOlderAndDamagedAgents(t *testing.T) {
	cache := t.TempDir()
	older, err := extract(cache, nativeName, []byte("older"))
	if err != nil {
		t.Fatal(err)
	}

	path, err := extract(cache, nativeName, []byte("newer"))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Dir(older)); !os.IsNotExist(err) {
		t.Fatal("the older agent was kept")
	}

	if err := os.WriteFile(path, []byte("damaged"), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := extract(cache, nativeName, []byte("newer")); err != nil {
		t.Fatal(err)
	}

	if content, err := os.ReadFile(path); err != nil || string(content) != "newer" {
		t.Fatalf("unexpected agent %q, %v", content, err)
	}
}
