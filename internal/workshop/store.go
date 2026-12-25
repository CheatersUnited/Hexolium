package workshop

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
)

type record struct {
	Candidates []definition.Value `json:"candidates,omitempty"`
	Run        time.Time          `json:"run"`
	Passed     bool               `json:"passed"`
}

type store struct {
	cheats  string
	records string
}

func (store store) definitions() []definition.Definition {
	paths, _ := filepath.Glob(filepath.Join(store.cheats, "*.json"))
	var definitions []definition.Definition
	for _, path := range paths {
		if parsed, err := readDefinition(path); err == nil && len(parsed.Cheats) > 0 {
			definitions = append(definitions, parsed)
		}
	}

	return definitions
}

func (store store) load(executable string) (definition.Definition, bool, error) {
	path, err := store.find(executable)
	if err != nil {
		return definition.Definition{}, false, err
	}

	parsed, err := readDefinition(path)
	if errors.Is(err, os.ErrNotExist) {
		return definition.Definition{}, false, nil
	}

	return parsed, err == nil, err
}

func (store store) save(content definition.Definition) error {
	path, err := store.find(content.Game.Executable)
	if err != nil {
		return err
	}

	if len(content.Cheats) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}

		return nil
	}

	return write(path, content)
}

func (store store) loadRecords(executable string) (map[string]record, error) {
	records := map[string]record{}
	content, err := os.ReadFile(store.recordPath(executable))
	if errors.Is(err, os.ErrNotExist) {
		return records, nil
	}

	if err != nil {
		return nil, err
	}

	if err := json.Unmarshal(content, &records); err != nil || records == nil {
		return map[string]record{}, nil
	}

	return records, nil
}

func (store store) saveRecords(executable string, records map[string]record) error {
	return write(store.recordPath(executable), records)
}

func (store store) recordPath(executable string) string {
	return filepath.Join(store.records, fileName(executable))
}

func (store store) find(executable string) (string, error) {
	paths, err := filepath.Glob(filepath.Join(store.cheats, "*.json"))
	if err != nil {
		return "", err
	}

	expected := filepath.Join(store.cheats, fileName(executable))
	for _, path := range paths {
		parsed, err := readDefinition(path)
		if err == nil && strings.EqualFold(parsed.Game.Executable, executable) {
			return path, nil
		}

		if err != nil && path == expected {
			return "", fmt.Errorf("your cheats in %s cannot be read: %w", path, err)
		}
	}

	return expected, nil
}

func readDefinition(path string) (definition.Definition, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return definition.Definition{}, err
	}

	return definition.Parse(content)
}

func fileName(executable string) string {
	return identifier(strings.TrimSuffix(strings.ToLower(executable), ".exe"), nil) + ".json"
}

func write(path string, content any) error {
	encoded, err := json.MarshalIndent(content, "", "  ")
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	temporary := path + ".new"
	if err := os.WriteFile(temporary, encoded, 0o644); err != nil {
		return err
	}

	return os.Rename(temporary, path)
}
