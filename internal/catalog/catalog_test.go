package catalog

import (
	"encoding/json"
	"testing"
	"testing/fstest"
	"time"

	"github.com/CheatersUnited/Hexolium/cheats"
	"github.com/CheatersUnited/Hexolium/exchange"
)

const content = `{"formatVersion": 1, "game": {"name": "Example", "executable": "Example.exe"}, "cheats": []}`

func TestChoosingAPack(t *testing.T) {
	bundled, err := FromFiles(fstest.MapFS{"a.json": {Data: []byte(content)}, "broken.json": {Data: []byte("{")}}, Bundled)
	if err == nil || len(bundled) != 1 {
		t.Fatalf("expected one pack and one problem, got %d and %v", len(bundled), err)
	}

	online, err := FromExchange(exchange.Catalog{Packs: []exchange.Pack{
		{ID: "old", UpdatedAt: time.Unix(1, 0), Creator: exchange.Creator{ID: "alice"}, Definition: json.RawMessage(content)},
		{ID: "new", UpdatedAt: time.Unix(2, 0), Creator: exchange.Creator{ID: "bob"}, Definition: json.RawMessage(content)},
		{ID: "broken", Definition: json.RawMessage(`{}`)},
	}})
	if err == nil || len(online) != 2 {
		t.Fatalf("expected two packs and one problem, got %d and %v", len(online), err)
	}

	packs := ForGame(append(online, bundled...), "EXAMPLE.exe")
	if len(packs) != 3 || packs[0].ID != "bundled:a" || packs[1].ID != "new" {
		t.Fatalf("unexpected order %+v", packs)
	}

	for expected, preference := range map[string]Preference{
		"bundled:a": {PackID: "removed"},
		"old":       {FavoriteCreators: []string{"alice"}},
		"new":       {FavoriteCreators: []string{"alice"}, PackID: "new"},
	} {
		if chosen := Choose(packs, preference); chosen.ID != expected {
			t.Errorf("chose %s instead of %s", chosen.ID, expected)
		}
	}
}

func TestBundledCheatsAreValid(t *testing.T) {
	packs, err := FromFiles(cheats.Files, Bundled)
	if err != nil || len(packs) == 0 {
		t.Fatalf("bundled cheats are broken: %v", err)
	}
}
