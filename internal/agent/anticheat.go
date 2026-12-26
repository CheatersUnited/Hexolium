package agent

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/CheatersUnited/Hexolium/catalyst/memory"
)

const antiCheatSearchDepth = 3

var antiCheatModules = map[string]string{
	"easyanticheat": "Easy Anti-Cheat",
	"beclient":      "BattlEye",
}

var antiCheatDirectories = map[string]string{
	"EasyAntiCheat": "Easy Anti-Cheat",
	"BattlEye":      "BattlEye",
}

func detectAntiCheat(modules []memory.Module, path string) string {
	for _, module := range modules {
		loaded := strings.TrimPrefix(strings.ToLower(module.Name), "lib")
		for prefix, name := range antiCheatModules {
			if strings.HasPrefix(loaded, prefix) {
				return name
			}
		}
	}

	directory := filepath.Dir(path)
	for range antiCheatSearchDepth {
		for entry, name := range antiCheatDirectories {
			if information, err := os.Stat(filepath.Join(directory, entry)); err == nil && information.IsDir() {
				return name
			}
		}

		directory = filepath.Dir(directory)
	}

	return ""
}
