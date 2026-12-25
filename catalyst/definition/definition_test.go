package definition

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const validDefinition = `{
	"formatVersion": 1,
	"game": {"name": "Example", "executable": "example.exe"},
	"cheats": [
		{"id": "no-damage", "name": "No Damage", "patch": {
			"location": {"signature": "83 68 10 07 C3"}, "original": "83 68 10 07", "replacement": "90 90 90 90"}},
		{"id": "ammo", "name": "Ammo", "value": {
			"location": {"signature": "A1 ?? ?? ?? ?? 83 68 10 07", "offset": 1},
			"resolution": "absolute", "pointers": [20], "type": "int32", "mode": "freeze", "default": 99}}
	]
}`

func TestDefinitionSurvivesRoundTrip(t *testing.T) {
	parsed, err := Parse([]byte(validDefinition))
	if err != nil {
		t.Fatal(err)
	}

	content, err := json.Marshal(parsed)
	if err != nil {
		t.Fatal(err)
	}

	again, err := Parse(content)
	if err != nil || !reflect.DeepEqual(parsed, again) {
		t.Fatalf("round trip changed the definition: %v", err)
	}
}

func TestParseRejectsInvalidDefinitions(t *testing.T) {
	replacements := map[string][2]string{
		"version":          {`"formatVersion": 1`, `"formatVersion": 2`},
		"path":             {`"example.exe"`, `"../example.exe"`},
		"duplicate":        {`"id": "ammo"`, `"id": "no-damage"`},
		"length":           {`"90 90 90 90"`, `"90 90"`},
		"type":             {`"int32"`, `"int33"`},
		"overflow":         {`"default": 99`, `"default": 9999999999`},
		"mode":             {`"freeze"`, `"melt"`},
		"unknown field":    {`"name": "Ammo"`, `"name": "Ammo", "script": "x"`},
		"trailing content": {"\t]\n}", "\t]\n} {}"},
	}

	for name, replacement := range replacements {
		content := strings.Replace(validDefinition, replacement[0], replacement[1], 1)
		if content == validDefinition {
			t.Fatalf("%s: replacement did not apply", name)
		}

		if _, err := Parse([]byte(content)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestValuesSurviveEncoding(t *testing.T) {
	for valueType, number := range map[ValueType]float64{
		Int8: -5, Uint8: 250, Int16: -300, Uint16: 65000, Int32: -70000, Uint32: 4000000000,
		Int64: -5000000000, Uint64: 5000000000, Float32: 1.5, Float64: -2.25,
	} {
		content, err := Value{Type: valueType}.Encode(number)
		if err != nil {
			t.Fatal(err)
		}

		if len(content) != valueType.Size() || valueType.Decode(content) != number {
			t.Errorf("%s: %v became %v", valueType, number, valueType.Decode(content))
		}
	}
}
