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
	effects    []*effect
	active     bool
	problem    string
}

type effect struct {
	definition definition.Effect
	address    uint64
	resolved   bool
	number     float64
	applied    bool
	problem    string
}

type change struct {
	address uint64
	content []byte
}

func New(process memory.Process, cheats []definition.Cheat) (*Engine, error) {
	engine := &Engine{process: process, stop: make(chan struct{}), stopped: make(chan struct{})}
	for _, entry := range cheats {
		created := &cheat{definition: entry}
		for _, part := range entry.Effects() {
			created.effects = append(created.effects, &effect{definition: part})
		}

		engine.cheats = append(engine.cheats, created)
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

	pending := map[string][]*effect{}
	for _, entry := range engine.cheats {
		for _, part := range entry.effects {
			if part.resolved {
				continue
			}

			name := strings.ToLower(part.definition.Location().Module)
			if part.definition.Location().Fixed() {
				engine.place(modules, name, part)
				continue
			}

			pending[name] = append(pending[name], part)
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

func (engine *Engine) place(modules []memory.Module, name string, entry *effect) {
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
		state := State{ID: entry.definition.ID, Available: true, Active: entry.active, Problem: entry.problem}
		if missing := entry.missing(); missing != nil {
			state.Available = false
			state.Problem = missing.problem
		}

		if first := entry.effects[0]; first.resolved && first.definition.Value != nil {
			value, err := engine.readValue(first)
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

	numbers, err := entry.numbers(number)
	if err != nil {
		return err
	}

	if entry.definition.Momentary() {
		return engine.applyOnce(entry, numbers)
	}

	if err := engine.checkConflict(entry); err != nil {
		return err
	}

	if !entry.active {
		if err := engine.applyPatches(entry); err != nil {
			return err
		}
	}

	for index, part := range entry.effects {
		part.number = numbers[index]
	}

	entry.active = true
	engine.hold(entry)
	return nil
}

func (cheat *cheat) missing() *effect {
	for _, part := range cheat.effects {
		if !part.resolved {
			return part
		}
	}

	return nil
}

func (cheat *cheat) numbers(chosen *float64) ([]float64, error) {
	if chosen != nil && cheat.definition.Value == nil {
		return nil, errors.New("this cheat does not take a value")
	}

	numbers := make([]float64, len(cheat.effects))
	for index, part := range cheat.effects {
		value := part.definition.Value
		if value == nil {
			continue
		}

		numbers[index] = value.Default
		if index == 0 && chosen != nil {
			numbers[index] = *chosen
		}

		if _, err := value.Encode(numbers[index]); err != nil {
			return nil, err
		}
	}

	return numbers, nil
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
			engine.holdAll()
		}
	}
}

func (engine *Engine) holdAll() {
	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	for _, entry := range engine.cheats {
		if entry.active {
			engine.hold(entry)
		}
	}
}

func (engine *Engine) hold(entry *cheat) {
	entry.problem = ""
	for _, part := range entry.effects {
		if part.definition.Value == nil {
			continue
		}

		if err := engine.holdValue(part); err != nil && entry.problem == "" {
			entry.problem = err.Error()
		}
	}
}

func (engine *Engine) holdValue(part *effect) error {
	pending, err := engine.prepare(part, part.number)
	if err != nil || pending == nil {
		return err
	}

	return engine.process.Write(pending.address, pending.content)
}

func (engine *Engine) applyOnce(entry *cheat, numbers []float64) error {
	changes := make([]*change, 0, len(entry.effects))
	for index, part := range entry.effects {
		pending, err := engine.prepare(part, numbers[index])
		if err != nil {
			return err
		}

		changes = append(changes, pending)
	}

	for _, pending := range changes {
		if err := engine.process.Write(pending.address, pending.content); err != nil {
			return err
		}
	}

	return nil
}

func (engine *Engine) prepare(part *effect, number float64) (*change, error) {
	value := part.definition.Value
	address, err := engine.valueAddress(part)
	if err != nil {
		return nil, err
	}

	if value.Mode != definition.Set && value.Mode != definition.Freeze {
		content := make([]byte, value.Type.Size())
		if err := engine.process.Read(address, content); err != nil {
			return nil, err
		}

		current := value.Type.Decode(content)
		switch {
		case value.Mode == definition.Add:
			number = value.Type.Clamp(current + number)
		case value.Mode == definition.AtLeast && current >= number, value.Mode == definition.AtMost && current <= number:
			return nil, nil
		}
	}

	content, err := definition.Value{Type: value.Type}.Encode(number)
	return &change{address: address, content: content}, err
}

func (engine *Engine) find(id string) (*cheat, error) {
	if engine.closed {
		return nil, errors.New("engine is closed")
	}

	for _, entry := range engine.cheats {
		if entry.definition.ID != id {
			continue
		}

		if missing := entry.missing(); missing != nil {
			return nil, fmt.Errorf("cheat %q is not available: %s", id, missing.problem)
		}

		return entry, nil
	}

	return nil, fmt.Errorf("unknown cheat %q", id)
}

func (engine *Engine) checkConflict(entry *cheat) error {
	for _, other := range engine.cheats {
		if other != entry && other.active && engine.overlap(entry, other) {
			return fmt.Errorf("switch off %q first, because both cheats change the same place", other.definition.Name)
		}
	}

	return nil
}

func (engine *Engine) overlap(left, right *cheat) bool {
	for _, part := range left.effects {
		start, end, err := engine.changedRange(part)
		if err != nil {
			continue
		}

		for _, other := range right.effects {
			otherStart, otherEnd, err := engine.changedRange(other)
			if err == nil && start < otherEnd && otherStart < end {
				return true
			}
		}
	}

	return false
}

func (engine *Engine) changedRange(part *effect) (uint64, uint64, error) {
	if patch := part.definition.Patch; patch != nil {
		return part.address, part.address + uint64(len(patch.Original)), nil
	}

	address, err := engine.valueAddress(part)
	return address, address + uint64(part.definition.Value.Type.Size()), err
}

func (engine *Engine) applyPatches(entry *cheat) error {
	for _, part := range entry.effects {
		patch := part.definition.Patch
		if patch == nil {
			continue
		}

		if err := engine.replaceCode(part.address, patch.Original, patch.Replacement); err != nil {
			return errors.Join(err, engine.revertPatches(entry))
		}

		part.applied = true
	}

	return nil
}

func (engine *Engine) revertPatches(entry *cheat) error {
	var problems []error
	for _, part := range entry.effects {
		if !part.applied {
			continue
		}

		patch := part.definition.Patch
		if err := engine.replaceCode(part.address, patch.Replacement, patch.Original); err != nil {
			problems = append(problems, err)
			continue
		}

		part.applied = false
	}

	return errors.Join(problems...)
}

func (engine *Engine) disable(entry *cheat) error {
	if !entry.active {
		return nil
	}

	if err := engine.revertPatches(entry); err != nil {
		return err
	}

	entry.active = false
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

func (engine *Engine) readValue(entry *effect) (float64, error) {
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

func (engine *Engine) valueAddress(entry *effect) (uint64, error) {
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

func (engine *Engine) scan(module memory.Module, entries []*effect) error {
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
