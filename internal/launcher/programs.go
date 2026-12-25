package launcher

import (
	"path"
	"slices"
	"strings"
)

var helpers = []string{"hexolium.exe", "hexolium-agent.exe", "start.exe", "steam.exe", "xalia.exe"}

func Programs(directory string) []string {
	paths, err := programPaths()
	if err != nil {
		return nil
	}

	return selectPrograms(paths, directory)
}

func selectPrograms(paths []string, directory string) []string {
	var programs []string
	for _, location := range paths {
		lowered := strings.ToLower(location)
		isSystem := strings.Contains(lowered, ":/windows/")
		isInside := directory == "" || strings.Contains(lowered, "/common/"+strings.ToLower(directory)+"/")
		if name := path.Base(location); !isSystem && isInside && strings.HasSuffix(lowered, ".exe") &&
			!slices.Contains(helpers, path.Base(lowered)) && !slices.Contains(programs, name) {
			programs = append(programs, name)
		}
	}

	slices.Sort(programs)
	return programs
}
