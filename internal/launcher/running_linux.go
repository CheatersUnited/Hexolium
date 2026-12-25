package launcher

import (
	"path/filepath"
	"slices"
	"strings"
)

func Running(executables []string) []string {
	processes, err := scan()
	if err != nil {
		return nil
	}

	return slices.DeleteFunc(slices.Clone(executables), func(executable string) bool {
		return !slices.ContainsFunc(processes, func(candidate process) bool {
			return !candidate.isServer() && strings.EqualFold(filepath.Base(candidate.program), executable)
		})
	})
}
