package catalog

import (
	"testing"
	"testing/fstest"

	"github.com/CheatersUnited/Hexolium/cheats"
)

const content = `{"formatVersion": 1, "game": {"name": "NAME", "executable": "Example.exe"}, "cheats": []}`

func TestLaterSourcesReplaceEarlierOnes(t *testing.T) {
	first := fstest.MapFS{"a.json": {Data: []byte(content)}, "broken.json": {Data: []byte("{")}}
	second := fstest.MapFS{"b.json": {Data: []byte(`{"formatVersion": 1, "game": {"name": "New", "executable": "example.exe"}, "cheats": []}`)}}
	definitions, err := Load(first, second)
	if err == nil {
		t.Fatal("expected the broken file to be reported")
	}

	if len(definitions) != 1 || definitions[0].Game.Name != "New" {
		t.Fatalf("unexpected definitions %+v", definitions)
	}
}

func TestBundledCheatsAreValid(t *testing.T) {
	definitions, err := Load(cheats.Files)
	if err != nil || len(definitions) == 0 {
		t.Fatalf("bundled cheats are broken: %v", err)
	}
}
