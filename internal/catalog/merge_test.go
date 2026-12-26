package catalog

import (
	"slices"
	"testing"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
)

func pack(id string, builds []string, cheats ...definition.Cheat) Pack {
	created := Pack{ID: id, Definition: definition.Definition{Game: definition.Game{Executable: "example.exe"}, Cheats: cheats}}
	for _, hash := range builds {
		created.Definition.Builds = append(created.Definition.Builds, definition.Build{Hash: hash})
	}

	return created
}

func TestCombineLeavesOutSameNames(t *testing.T) {
	first := pack("first", []string{"a", "b"}, definition.Cheat{ID: "health", Name: "God Mode"}, definition.Cheat{ID: "speed", Name: "Speed +10"})
	second := pack("second", []string{"b", "c"},
		definition.Cheat{ID: "god", Name: " godmode "}, definition.Cheat{ID: "health", Name: "Armor"}, definition.Cheat{ID: "speed", Name: "Speed -10"})
	merge := Combine([]Pack{first, second})
	var identifiers []string
	for _, cheat := range merge.Definition().Cheats {
		identifiers = append(identifiers, cheat.ID)
	}

	if !slices.Equal(identifiers, []string{"health", "speed", "health-2", "speed-2"}) {
		t.Fatalf("unexpected cheats %v", identifiers)
	}

	if len(merge.LeftOut) != 1 || merge.LeftOut[0].SourceID != "god" || merge.Cheats[2].SourceID != "health" || merge.Cheats[2].Pack.ID != "second" {
		t.Fatalf("unexpected merge %+v", merge)
	}

	if builds := merge.Definition().Builds; len(builds) != 1 || builds[0].Hash != "b" {
		t.Fatalf("unexpected builds %+v", builds)
	}

	if len(first.Definition.Builds) != 2 || first.Definition.Builds[0].Hash != "a" {
		t.Fatal("the original pack was changed")
	}
}

func TestCombineKeepsOnePackUnchanged(t *testing.T) {
	only := pack("only", []string{"a"}, definition.Cheat{ID: "one", Name: "Same"}, definition.Cheat{ID: "two", Name: "Same"})
	merge := Combine([]Pack{only})
	if len(merge.Cheats) != 2 || len(merge.LeftOut) != 0 || len(merge.Definition().Builds) != 1 {
		t.Fatalf("unexpected merge %+v", merge)
	}
}
