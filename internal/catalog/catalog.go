package catalog

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
)

func Load(sources ...fs.FS) ([]definition.Definition, error) {
	found := map[string]definition.Definition{}
	var problems []error
	for _, source := range sources {
		names, err := fs.Glob(source, "*.json")
		if err != nil {
			return nil, err
		}

		for _, name := range names {
			content, err := fs.ReadFile(source, name)
			if err != nil {
				problems = append(problems, err)
				continue
			}

			parsed, err := definition.Parse(content)
			if err != nil {
				problems = append(problems, fmt.Errorf("%s: %w", name, err))
				continue
			}

			found[strings.ToLower(parsed.Game.Executable)] = parsed
		}
	}

	definitions := slices.SortedFunc(maps.Values(found), func(left, right definition.Definition) int {
		return cmp.Compare(left.Game.Name, right.Game.Name)
	})

	return definitions, errors.Join(problems...)
}
