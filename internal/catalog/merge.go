package catalog

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
)

type MergedCheat struct {
	definition.Cheat
	Pack     Pack
	SourceID string
}

type Merge struct {
	Packs   []Pack
	Cheats  []MergedCheat
	LeftOut []MergedCheat
}

func Combine(packs []Pack) Merge {
	merge := Merge{Packs: packs}
	names := map[string]bool{}
	identifiers := map[string]bool{}
	for _, pack := range packs {
		var added []string
		for _, cheat := range pack.Definition.Cheats {
			merged := MergedCheat{Cheat: cheat, Pack: pack, SourceID: cheat.ID}
			name := comparableName(cheat.Name)
			if name != "" && names[name] {
				merge.LeftOut = append(merge.LeftOut, merged)
				continue
			}

			for number := 2; identifiers[merged.ID]; number++ {
				merged.ID = fmt.Sprintf("%s-%d", cheat.ID, number)
			}

			identifiers[merged.ID] = true
			added = append(added, name)
			merge.Cheats = append(merge.Cheats, merged)
		}

		for _, name := range added {
			names[name] = true
		}
	}

	return merge
}

func (merge Merge) Definition() definition.Definition {
	combined := merge.Packs[0].Definition
	combined.Cheats = make([]definition.Cheat, 0, len(merge.Cheats))
	for _, cheat := range merge.Cheats {
		combined.Cheats = append(combined.Cheats, cheat.Cheat)
	}

	combined.Builds = slices.DeleteFunc(slices.Clone(combined.Builds), func(build definition.Build) bool {
		return slices.ContainsFunc(merge.Cheats, func(cheat MergedCheat) bool {
			_, tested := cheat.Pack.Definition.FindBuild(build.Hash)
			return !tested
		})
	})
	return combined
}

func comparableName(name string) string {
	return strings.Map(func(character rune) rune {
		if unicode.IsSpace(character) {
			return -1
		}

		return unicode.ToLower(character)
	}, name)
}
