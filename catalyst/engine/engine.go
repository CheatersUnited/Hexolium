package engine

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/memory"
	"github.com/CheatersUnited/Hexolium/catalyst/signature"
)

const freezeInterval = 50 * time.Millisecond

type State struct {
	ID        string   `json:"id"`
	Available bool     `json:"available"`
	Active    bool     `json:"active"`
	Value     *float64 `json:"value,omitempty"`
	Problem   string   `json:"problem,omitempty"`
}

type Engine struct {
	mutex   sync.Mutex
	process memory.Process
	cheats  []*cheat
	stop    chan struct{}
	stopped chan struct{}
	closed  bool
}

type cheat struct {
	definition definition.Cheat
	address    uint64
	resolved   bool
	active     bool
	frozen     []byte
	problem    string
}

func New(process memory.Process, cheats []definition.Cheat) (*Engine, error) {
	engine := &Engine{process: process, stop: make(chan struct{}), stopped: make(chan struct{})}
	for _, entry := range cheats {
		engine.cheats = append(engine.cheats, &cheat{definition: entry})
	}

	if err := engine.Refresh(); err != nil {
		return nil, err
	}

	go engine.freeze()
	return engine, nil
}

func (engine *Engine) Refresh() error {
	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	modules, err := engine.process.Modules()
	if err != nil {
		return err
	}

	pending := map[string][]*cheat{}
	for _, entry := range engine.cheats {
		if !entry.resolved {
			name := strings.ToLower(entry.definition.Location().Module)
			if entry.definition.Location().Fixed() {
				engine.place(modules, name, entry)
				continue
			}

			pending[name] = append(pending[name], entry)
		}
	}

	for name, entries := range pending {
		module, ok := findModule(modules, name)
		if !ok {
			for _, entry := range entries {
				entry.problem = fmt.Sprintf("module %q is not loaded", name)
			}

			continue
		}

		if err := engine.scan(module, entries); err != nil {
			return err
		}
	}

	return nil
}

func (engine *Engine) place(modules []memory.Module, name string, entry *cheat) {
	module, ok := findModule(modules, name)
	if !ok {
		entry.problem = fmt.Sprintf("module %q is not loaded", name)
		return
	}

	location := entry.definition.Location()
	hash, err := engine.process.ModuleHash(module)
	switch {
	case err != nil:
		entry.problem = err.Error()
	case hash != location.Hash:
		entry.problem = "this cheat was made for another version of the game"
	case uint64(location.Offset) >= module.Size:
		entry.problem = "the address is outside of the module"
	default:
		entry.address = module.Base + uint64(location.Offset)
		entry.resolved = true
		entry.problem = ""
	}
}

func (engine *Engine) States() []State {
	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	states := make([]State, 0, len(engine.cheats))
	for _, entry := range engine.cheats {
		state := State{ID: entry.definition.ID, Available: entry.resolved, Active: entry.active, Problem: entry.problem}
		if entry.resolved && entry.definition.Value != nil {
			value, err := engine.readValue(entry)
			if err != nil {
				state.Problem = err.Error()
			} else {
				state.Value = &value
			}
		}

		states = append(states, state)
	}

	return states
}

func (engine *Engine) Enable(id string, number *float64) error {
	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	entry, err := engine.find(id)
	if err != nil {
		return err
	}

	if entry.definition.Patch != nil {
		if number != nil {
			return errors.New("this cheat does not take a value")
		}

		if err := engine.checkConflict(entry); err != nil {
			return err
		}

		return engine.applyPatch(entry)
	}

	value := entry.definition.Value
	if number == nil {
		number = &value.Default
	}

	content, err := value.Encode(*number)
	if err != nil {
		return err
	}

	if value.Mode == definition.Freeze {
		if err := engine.checkConflict(entry); err != nil {
			return err
		}

		entry.frozen = content
		entry.active = true
		if err := engine.writeValue(entry, content); err != nil {
			entry.problem = err.Error()
		}

		return nil
	}

	return engine.writeValue(entry, content)
}

func (engine *Engine) Disable(id string) error {
	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	entry, err := engine.find(id)
	if err != nil {
		return err
	}

	return engine.disable(entry)
}

func (engine *Engine) Close() error {
	engine.mutex.Lock()
	if engine.closed {
		engine.mutex.Unlock()
		return nil
	}

	engine.closed = true
	close(engine.stop)
	engine.mutex.Unlock()
	<-engine.stopped

	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	var problems []error
	for _, entry := range engine.cheats {
		if err := engine.disable(entry); err != nil {
			problems = append(problems, fmt.Errorf("disable %s: %w", entry.definition.ID, err))
		}
	}

	return errors.Join(problems...)
}

func (engine *Engine) freeze() {
	defer close(engine.stopped)
	ticker := time.NewTicker(freezeInterval)
	defer ticker.Stop()
	for {
		select {
		case <-engine.stop:
			return
		case <-ticker.C:
			engine.writeFrozenValues()
		}
	}
}

func (engine *Engine) writeFrozenValues() {
	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	for _, entry := range engine.cheats {
		if entry.frozen == nil {
			continue
		}

		entry.problem = ""
		if err := engine.writeValue(entry, entry.frozen); err != nil {
			entry.problem = err.Error()
		}
	}
}

func (engine *Engine) find(id string) (*cheat, error) {
	if engine.closed {
		return nil, errors.New("engine is closed")
	}

	for _, entry := range engine.cheats {
		if entry.definition.ID != id {
			continue
		}

		if !entry.resolved {
			return nil, fmt.Errorf("cheat %q is not available: %s", id, entry.problem)
		}

		return entry, nil
	}

	return nil, fmt.Errorf("unknown cheat %q", id)
}

func (engine *Engine) checkConflict(entry *cheat) error {
	start, end, err := engine.changedRange(entry)
	if err != nil {
		return nil
	}

	for _, other := range engine.cheats {
		if other == entry || !other.active {
			continue
		}

		otherStart, otherEnd, err := engine.changedRange(other)
		if err == nil && start < otherEnd && otherStart < end {
			return fmt.Errorf("switch off %q first, because both cheats change the same place", other.definition.Name)
		}
	}

	return nil
}

func (engine *Engine) changedRange(entry *cheat) (uint64, uint64, error) {
	if patch := entry.definition.Patch; patch != nil {
		return entry.address, entry.address + uint64(len(patch.Original)), nil
	}

	address, err := engine.valueAddress(entry)
	return address, address + uint64(entry.definition.Value.Type.Size()), err
}

func (engine *Engine) applyPatch(entry *cheat) error {
	if entry.active {
		return nil
	}

	patch := entry.definition.Patch
	if err := engine.replaceCode(entry.address, patch.Original, patch.Replacement); err != nil {
		return err
	}

	entry.active = true
	return nil
}

func (engine *Engine) disable(entry *cheat) error {
	if !entry.active {
		return nil
	}

	if patch := entry.definition.Patch; patch != nil {
		if err := engine.replaceCode(entry.address, patch.Replacement, patch.Original); err != nil {
			return err
		}
	}

	entry.active = false
	entry.frozen = nil
	entry.problem = ""
	return nil
}

func (engine *Engine) replaceCode(address uint64, expected, replacement []byte) error {
	current := make([]byte, len(expected))
	if err := engine.process.Read(address, current); err != nil {
		return err
	}

	if !bytes.Equal(current, expected) {
		return fmt.Errorf("code at %#x is % x instead of % x", address, current, expected)
	}

	return engine.process.WriteCode(address, replacement)
}

func (engine *Engine) readValue(entry *cheat) (float64, error) {
	address, err := engine.valueAddress(entry)
	if err != nil {
		return 0, err
	}

	content := make([]byte, entry.definition.Value.Type.Size())
	if err := engine.process.Read(address, content); err != nil {
		return 0, err
	}

	return entry.definition.Value.Type.Decode(content), nil
}

func (engine *Engine) writeValue(entry *cheat, content []byte) error {
	address, err := engine.valueAddress(entry)
	if err != nil {
		return err
	}

	return engine.process.Write(address, content)
}

func (engine *Engine) valueAddress(entry *cheat) (uint64, error) {
	value := entry.definition.Value
	address := entry.address
	switch value.Resolution {
	case definition.Absolute:
		pointer, err := memory.ReadPointer(engine.process, address)
		if err != nil {
			return 0, err
		}

		address = pointer
	case definition.Relative:
		content := make([]byte, 4)
		if err := engine.process.Read(address, content); err != nil {
			return 0, err
		}

		displacement := int64(int32(binary.LittleEndian.Uint32(content)))
		address += uint64(4 + value.TrailingBytes + displacement)
	}

	for _, offset := range value.Pointers {
		pointer, err := memory.ReadPointer(engine.process, address)
		if err != nil {
			return 0, err
		}

		address = pointer + uint64(offset)
	}

	return address, nil
}

func (engine *Engine) scan(module memory.Module, entries []*cheat) error {
	regions, err := engine.process.ReadableRegions(module)
	if err != nil {
		return err
	}

	signatures := make([]signature.Signature, len(entries))
	matches := make([][]uint64, len(entries))
	for index, entry := range entries {
		if signatures[index], err = signature.Parse(entry.definition.Location().Signature); err != nil {
			return err
		}
	}

	for _, region := range regions {
		content := make([]byte, region.Size)
		if err := engine.process.Read(region.Base, content); err != nil {
			return err
		}

		for index, parsed := range signatures {
			for _, match := range parsed.Find(content, 2-len(matches[index])) {
				matches[index] = append(matches[index], region.Base+uint64(match))
			}
		}
	}

	for index, entry := range entries {
		switch len(matches[index]) {
		case 0:
			entry.problem = "signature was not found"
		case 1:
			entry.address = matches[index][0] + uint64(entry.definition.Location().Offset)
			entry.resolved = true
			entry.problem = ""
		default:
			entry.problem = "signature is ambiguous"
		}
	}

	return nil
}

func findModule(modules []memory.Module, name string) (memory.Module, bool) {
	if name == "" && len(modules) > 0 {
		return modules[0], true
	}

	for _, module := range modules {
		if strings.EqualFold(module.Name, name) {
			return module, true
		}
	}

	return memory.Module{}, false
}
