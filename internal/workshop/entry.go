package workshop

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
)

type Kind string

const (
	ValueKind Kind = "value"
	PatchKind Kind = "patch"
)

type Entry struct {
	ID            string                `json:"id"`
	Name          string                `json:"name"`
	Description   string                `json:"description"`
	Category      string                `json:"category"`
	Kind          Kind                  `json:"kind"`
	Module        string                `json:"module"`
	Signature     string                `json:"signature"`
	Hash          string                `json:"hash"`
	Offset        int64                 `json:"offset"`
	Resolution    definition.Resolution `json:"resolution"`
	TrailingBytes int64                 `json:"trailingBytes"`
	Pointers      []int64               `json:"pointers"`
	Type          definition.ValueType  `json:"type"`
	Mode          definition.Mode       `json:"mode"`
	Default       float64               `json:"default"`
	Minimum       *float64              `json:"minimum"`
	Maximum       *float64              `json:"maximum"`
	Original      string                `json:"original"`
	Replacement   string                `json:"replacement"`
	Additional    []Entry               `json:"additional"`
}

var forbiddenIdentifierText = regexp.MustCompile(`[^a-z0-9]+`)

func newEntry(cheat definition.Cheat) Entry {
	entry := newEffectEntry(definition.Effect{Name: cheat.Name, Value: cheat.Value, Patch: cheat.Patch})
	entry.ID = cheat.ID
	entry.Description = cheat.Description
	entry.Category = cheat.Category
	for _, effect := range cheat.Additional {
		entry.Additional = append(entry.Additional, newEffectEntry(effect))
	}

	return entry
}

func newEffectEntry(effect definition.Effect) Entry {
	location := effect.Location()
	entry := Entry{
		Name:       effect.Name,
		Kind:       PatchKind,
		Module:     location.Module,
		Signature:  location.Signature,
		Hash:       location.Hash,
		Offset:     location.Offset,
		Resolution: definition.Direct,
		Pointers:   []int64{},
		Type:       definition.Int32,
		Mode:       definition.Freeze,
		Additional: []Entry{},
	}
	if patch := effect.Patch; patch != nil {
		entry.Original = formatBytes(patch.Original)
		entry.Replacement = formatBytes(patch.Replacement)
		return entry
	}

	value := effect.Value
	entry.Kind = ValueKind
	entry.Resolution = value.Resolution
	entry.TrailingBytes = value.TrailingBytes
	entry.Pointers = append(entry.Pointers, value.Pointers...)
	entry.Type = value.Type
	entry.Mode = value.Mode
	entry.Default = value.Default
	entry.Minimum = value.Minimum
	entry.Maximum = value.Maximum
	return entry
}

func (entry Entry) cheat() (definition.Cheat, error) {
	cheat := definition.Cheat{
		ID:          entry.ID,
		Name:        strings.TrimSpace(entry.Name),
		Description: strings.TrimSpace(entry.Description),
		Category:    strings.TrimSpace(entry.Category),
	}
	if cheat.Name == "" {
		return cheat, errors.New("give the cheat a name")
	}

	main, err := entry.effect()
	if err != nil {
		return cheat, err
	}

	cheat.Value = main.Value
	cheat.Patch = main.Patch
	for _, additional := range entry.Additional {
		effect, err := additional.effect()
		if err != nil {
			return cheat, fmt.Errorf("%s: %w", additional.Name, err)
		}

		cheat.Additional = append(cheat.Additional, effect)
	}

	return cheat, nil
}

func (entry Entry) effect() (definition.Effect, error) {
	effect := definition.Effect{Name: strings.TrimSpace(entry.Name)}
	location := definition.Location{
		Module:    strings.TrimSpace(entry.Module),
		Signature: strings.ToUpper(strings.Join(strings.Fields(entry.Signature), " ")),
		Hash:      entry.Hash,
		Offset:    entry.Offset,
	}
	if entry.Kind == PatchKind {
		var original, replacement definition.Bytes
		if err := parseBytes(entry.Original, &original); err != nil {
			return effect, fmt.Errorf("original bytes: %w", err)
		}

		if err := parseBytes(entry.Replacement, &replacement); err != nil {
			return effect, fmt.Errorf("replacement bytes: %w", err)
		}

		effect.Patch = &definition.Patch{Location: location, Original: original, Replacement: replacement}
		return effect, nil
	}

	effect.Value = &definition.Value{
		Location:      location,
		Resolution:    entry.Resolution,
		TrailingBytes: entry.TrailingBytes,
		Pointers:      slices.Clone(entry.Pointers),
		Type:          entry.Type,
		Mode:          entry.Mode,
		Default:       entry.Default,
		Minimum:       entry.Minimum,
		Maximum:       entry.Maximum,
	}
	if entry.Resolution != definition.Relative {
		effect.Value.TrailingBytes = 0
	}

	return effect, nil
}

func formatBytes(content definition.Bytes) string {
	return strings.ToUpper(fmt.Sprintf("% x", []byte(content)))
}

func parseBytes(text string, content *definition.Bytes) error {
	return content.UnmarshalJSON([]byte(strconv.Quote(text)))
}

func identifier(name string, cheats []definition.Cheat) string {
	base := strings.Trim(forbiddenIdentifierText.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if base == "" {
		base = "cheat"
	}

	candidate := base
	for number := 2; slices.ContainsFunc(cheats, func(cheat definition.Cheat) bool { return cheat.ID == candidate }); number++ {
		candidate = base + "-" + strconv.Itoa(number)
	}

	return candidate
}
