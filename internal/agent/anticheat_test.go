package agent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CheatersUnited/Hexolium/catalyst/memory"
)

func TestDetectAntiCheat(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Binaries", "Win64", "game.exe")
	if name := detectAntiCheat([]memory.Module{{Name: "game.exe"}}, path); name != "" {
		t.Fatalf("unexpected detection of %s", name)
	}

	if name := detectAntiCheat([]memory.Module{{Name: "EasyAntiCheat_x64.dll"}}, path); name != "Easy Anti-Cheat" {
		t.Fatalf("module was not detected: %q", name)
	}

	if name := detectAntiCheat([]memory.Module{{Name: "libeasyanticheat.so"}}, path); name != "Easy Anti-Cheat" {
		t.Fatalf("Linux library was not detected: %q", name)
	}

	if err := os.Mkdir(filepath.Join(root, "BattlEye"), 0o755); err != nil {
		t.Fatal(err)
	}

	if name := detectAntiCheat(nil, path); name != "BattlEye" {
		t.Fatalf("directory was not detected: %q", name)
	}
}
