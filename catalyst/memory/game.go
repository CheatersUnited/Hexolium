package memory

import (
	"slices"
	"strings"
)

const steamGames = "/steamapps/common/"

var steamTools = []string{"proton", "steamlinuxruntime", "steam linux runtime"}

func IsLinuxGame(path string) bool {
	_, inside, found := strings.Cut(strings.ToLower(path), steamGames)
	return found && strings.HasPrefix(path, "/") && strings.Contains(inside, "/") &&
		!slices.ContainsFunc(steamTools, func(tool string) bool { return strings.HasPrefix(inside, tool) })
}
