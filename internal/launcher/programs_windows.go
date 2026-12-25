package launcher

import (
	"strings"

	"github.com/CheatersUnited/Hexolium/catalyst/memory"
)

func programPaths() ([]string, error) {
	paths, err := memory.ProgramPaths()
	for index, path := range paths {
		paths[index] = strings.ReplaceAll(path, `\`, "/")
	}

	return paths, err
}
