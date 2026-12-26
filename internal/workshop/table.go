package workshop

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/discovery"
	"github.com/CheatersUnited/Hexolium/catalyst/signature"
	"github.com/CheatersUnited/Hexolium/internal/cheatengine"
)

const maximumTableSize = 32 << 20

type Table struct {
	Name    string       `json:"name"`
	Entries []TableEntry `json:"entries"`
}

type TableEntry struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Kind     Kind   `json:"kind"`
	Problem  string `json:"problem"`
}

type ImportResult struct {
	Imported int            `json:"imported"`
	Failed   []FailedImport `json:"failed"`
}

type FailedImport struct {
	Name    string `json:"name"`
	Problem string `json:"problem"`
}

func (workshop *Workshop) LocateAddress(address, offsets string, valueType definition.ValueType) (*Entry, error) {
	workshop.mutex.Lock()
	program := workshop.game.Executable
	workshop.mutex.Unlock()
	parsed, err := cheatengine.ParseProgramAddress(address, program)
	if err != nil {
		return nil, err
	}

	for _, field := range strings.FieldsFunc(offsets, func(character rune) bool { return character == ',' || character == ' ' }) {
		offset, err := cheatengine.ParseOffset(field)
		if err != nil {
			return nil, err
		}

		parsed.Pointers = append(parsed.Pointers, offset)
	}

	found, err := perform(workshop, func(connection Connection) ([]definition.Value, error) {
		return connection.LocateValue(place(parsed), valueType)
	})
	if err != nil {
		return nil, err
	}

	workshop.mutex.Lock()
	workshop.candidates = found
	workshop.mutex.Unlock()
	entry := newEntry(definition.Cheat{Value: &found[0]})
	return &entry, nil
}

func (workshop *Workshop) OpenTable() (*Table, error) {
	path, err := workshop.options.ChooseTable()
	if err != nil || path == "" {
		return nil, err
	}

	information, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	if information.Size() > maximumTableSize {
		return nil, errors.New("this table is too large")
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	entries, err := cheatengine.ParseTable(bytes.NewReader(content))
	if err != nil {
		return nil, err
	}

	workshop.mutex.Lock()
	workshop.table = entries
	workshop.mutex.Unlock()
	opened := Table{Name: filepath.Base(path), Entries: make([]TableEntry, 0, len(entries))}
	for _, entry := range entries {
		converted := TableEntry{Name: entry.Name, Category: entry.Category, Kind: ValueKind}
		if entry.Patch != nil {
			converted.Kind = PatchKind
		}

		if entry.Problem != nil {
			converted.Problem = entry.Problem.Error()
		}

		opened.Entries = append(opened.Entries, converted)
	}

	return &opened, nil
}

func (workshop *Workshop) ImportTable(positions []int) (ImportResult, error) {
	result := ImportResult{Failed: []FailedImport{}}
	workshop.operation.Lock()
	defer workshop.operation.Unlock()
	workshop.mutex.Lock()
	connection, entries, executable := workshop.connection, workshop.table, workshop.game.Executable
	workshop.mutex.Unlock()
	if connection == nil {
		return result, errNotConnected
	}

	type located struct {
		cheat      definition.Cheat
		candidates []definition.Value
	}

	var found []located
	for _, position := range positions {
		if position < 0 || position >= len(entries) {
			return result, errors.New("open the table again")
		}

		entry := entries[position]
		cheat, candidates, err := locateEntry(connection, entry, executable)
		if err != nil {
			result.Failed = append(result.Failed, FailedImport{Name: entry.Name, Problem: err.Error()})
			continue
		}

		found = append(found, located{cheat: cheat, candidates: candidates})
	}

	err := workshop.change(func(draft *definition.Definition, records map[string]record) error {
		for _, current := range found {
			cheat := current.cheat
			if slices.ContainsFunc(draft.Cheats, func(existing definition.Cheat) bool { return samePlace(existing, cheat) }) {
				result.Failed = append(result.Failed, FailedImport{Name: cheat.Name, Problem: "you already have a cheat for this place"})
				continue
			}

			cheat.ID = identifier(cheat.Name, draft.Cheats)
			if err := definition.ValidateCheats([]definition.Cheat{cheat}); err != nil {
				result.Failed = append(result.Failed, FailedImport{Name: cheat.Name, Problem: err.Error()})
				continue
			}

			draft.Cheats = append(draft.Cheats, cheat)
			records[cheat.ID] = workshop.newRecord(cheat, current.candidates)
			result.Imported++
		}

		return nil
	})
	if err != nil {
		return ImportResult{Failed: []FailedImport{}}, err
	}

	return result, workshop.reload()
}

func locateEntry(connection Connection, entry cheatengine.Entry, executable string) (definition.Cheat, []definition.Value, error) {
	cheat := definition.Cheat{Name: entry.Name, Category: entry.Category}
	if entry.Problem != nil {
		return cheat, nil, entry.Problem
	}

	if entry.Patch != nil {
		patch, err := locatePatch(connection, *entry.Patch, executable)
		cheat.Patch = &patch
		return cheat, nil, err
	}

	target := place(entry.Address)
	target.StaticOnly = true
	found, err := connection.LocateValue(target, entry.Type)
	if err != nil {
		return cheat, nil, err
	}

	value := found[0]
	if entry.Value != nil {
		value.Default = *entry.Value
	}

	cheat.Value = &value
	return cheat, found, nil
}

func locatePatch(connection Connection, wanted cheatengine.Patch, executable string) (definition.Patch, error) {
	if wanted.Signature == "" {
		patch, err := connection.LocateCode(place(wanted.Address), len(wanted.Replacement))
		if err != nil {
			return patch, err
		}

		if len(wanted.Original) > 0 && !bytes.Equal(patch.Original, wanted.Original) {
			return patch, errors.New("the game has other code at this place, so the script was made for another version")
		}

		patch.Replacement = wanted.Replacement
		return patch, nil
	}

	patch := definition.Patch{
		Location:    definition.Location{Module: wanted.Address.Module, Signature: wanted.Signature, Offset: int64(wanted.Address.Offset)},
		Original:    wanted.Original,
		Replacement: wanted.Replacement,
	}
	if strings.EqualFold(patch.Location.Module, executable) {
		patch.Location.Module = ""
	}

	if len(patch.Original) == 0 {
		original, ok := signature.Bytes(wanted.Signature, int(patch.Location.Offset), len(patch.Replacement))
		if !ok {
			return patch, errors.New("the script does not say which bytes it replaces")
		}

		patch.Original = original
	}

	return patch, nil
}

func place(address cheatengine.Address) discovery.Place {
	return discovery.Place{Module: address.Module, Address: address.Offset, Pointers: address.Pointers}
}
