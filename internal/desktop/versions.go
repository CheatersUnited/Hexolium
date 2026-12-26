package desktop

import (
	"runtime"
	"slices"
	"sync"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/internal/catalog"
	"github.com/CheatersUnited/Hexolium/internal/steam"
)

type version struct {
	directory  string
	build      string
	executable string
}

type versions struct {
	mutex sync.Mutex
	known map[version]bool
}

func (versions *versions) contains(game steam.Game, executable string) bool {
	versions.mutex.Lock()
	defer versions.mutex.Unlock()
	key := version{directory: game.Directory, build: game.Build, executable: executable}
	found, known := versions.known[key]
	if known {
		return found
	}

	if versions.known == nil {
		versions.known = map[version]bool{}
	}

	versions.known[key] = steam.Contains(game, executable)
	return versions.known[key]
}

func withoutOtherVersions(games []Game) []Game {
	return slices.DeleteFunc(games, func(game Game) bool {
		return game.OtherVersion && slices.ContainsFunc(games, func(other Game) bool {
			return other.AppID == game.AppID && other.Installed && !other.OtherVersion
		})
	})
}

func isPlayable(pack catalog.Pack) bool {
	return runtime.GOOS != "windows" || !definition.IsLinuxProgram(pack.Definition.Game.Executable)
}
