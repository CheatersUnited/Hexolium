package launcher

import (
	"slices"

	"github.com/CheatersUnited/Hexolium/catalyst/memory"
)

func Running(executables []string) []string {
	return slices.DeleteFunc(slices.Clone(executables), func(executable string) bool {
		return !memory.IsRunning(executable)
	})
}
