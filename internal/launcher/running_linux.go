package launcher

import (
	"path/filepath"
	"slices"
	"strings"
)

func Running(executables []string) []string {
	paths, err := programPaths()
	if err != nil {
		return nil
	}

	return slices.DeleteFunc(slices.Clone(executables), func(executable string) bool {
		return !slices.ContainsFunc(paths, func(path string) bool { return strings.EqualFold(filepath.Base(path), executable) })
	})
}
