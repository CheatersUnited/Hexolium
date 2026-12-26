package discovery

import (
	"errors"
	"fmt"
	"strings"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/memory"
	"github.com/CheatersUnited/Hexolium/catalyst/search"
)

type Place struct {
	Module     string  `json:"module,omitempty"`
	Address    uint64  `json:"address"`
	Pointers   []int64 `json:"pointers,omitempty"`
	StaticOnly bool    `json:"staticOnly,omitempty"`
}

var (
	ErrNoPath     = errors.New("no way to this address survives a restart of the game")
	errDynamic    = errors.New("this address was only valid until the game was closed. Find the value again and enter its current address")
	errOutside    = errors.New("this address is not inside of the game or one of its modules")
	errUnreadable = errors.New("the game has no memory at this address right now")
)

func LocateValue(process search.Process, place Place, valueType definition.ValueType) ([]definition.Value, error) {
	modules, err := process.Modules()
	if err != nil {
		return nil, err
	}

	start, err := place.start(modules)
	if err != nil {
		return nil, err
	}

	module, ok := findModule(modules, start)
	if !ok && place.StaticOnly {
		return nil, errDynamic
	}

	if !ok {
		return locateDynamic(process, start, place.Pointers, valueType)
	}

	references, err := findReferences(process, modules, []path{{start: start}})
	if err != nil {
		return nil, err
	}

	fixed, err := fixedLocation(process, modules, module, start)
	if err != nil {
		return nil, err
	}

	created := definition.Value{
		Location:   fixed,
		Resolution: definition.Direct,
		Pointers:   place.Pointers,
		Type:       valueType,
		Mode:       definition.Freeze,
	}
	if address, err := follow(process, start, place.Pointers); err == nil {
		created.Default = currentValue(process, address, created)
	}

	found := []definition.Value{created}
	if known, ok := references[start]; ok {
		created.Location = known.location
		created.Resolution = known.resolution
		created.TrailingBytes = known.trailingBytes
		found = []definition.Value{created, found[0]}
	}

	return found, nil
}

func LocateCode(process memory.Process, place Place, size int) (definition.Patch, error) {
	modules, err := process.Modules()
	if err != nil {
		return definition.Patch{}, err
	}

	start, err := place.start(modules)
	if err != nil {
		return definition.Patch{}, err
	}

	module, ok := findModule(modules, start)
	if !ok {
		return definition.Patch{}, errOutside
	}

	created := definition.Patch{Original: make([]byte, size)}
	if err := process.Read(start, created.Original); err != nil {
		return definition.Patch{}, errUnreadable
	}

	loaded, err := loadImage(process, module, modules)
	if err != nil {
		return definition.Patch{}, err
	}

	if current, position, ok := loaded.section(start); ok {
		if text, ok := loaded.signature(current, position); ok {
			created.Location = definition.Location{Module: moduleName(modules, module), Signature: text}
			return created, nil
		}
	}

	created.Location, err = fixedLocation(process, modules, module, start)
	return created, err
}

func (place Place) start(modules []memory.Module) (uint64, error) {
	if place.Module == "" {
		return place.Address, nil
	}

	for _, module := range modules {
		if !strings.EqualFold(module.Name, place.Module) {
			continue
		}

		if place.Address >= module.Size {
			return 0, fmt.Errorf("the address is outside of %s", module.Name)
		}

		return module.Base + place.Address, nil
	}

	return 0, fmt.Errorf("%s is not loaded by the game", place.Module)
}

func locateDynamic(process search.Process, address uint64, pointers []int64, valueType definition.ValueType) ([]definition.Value, error) {
	address, err := follow(process, address, pointers)
	if err != nil || process.Read(address, make([]byte, valueType.Size())) != nil {
		return nil, errUnreadable
	}

	found, err := FindPaths(process, address, valueType)
	if err == nil && len(found) == 0 {
		err = ErrNoPath
	}

	for index := range found {
		found[index].Default = currentValue(process, address, found[index])
	}

	return found, err
}

func follow(process memory.Process, address uint64, pointers []int64) (uint64, error) {
	for _, offset := range pointers {
		pointer, err := memory.ReadPointer(process, address)
		if err != nil {
			return 0, err
		}

		address = pointer + uint64(offset)
	}

	return address, nil
}

func currentValue(process memory.Process, address uint64, value definition.Value) float64 {
	content := make([]byte, value.Type.Size())
	if process.Read(address, content) != nil {
		return 0
	}

	current := value.Type.Decode(content)
	if _, err := value.Encode(current); err != nil {
		return 0
	}

	return current
}

func fixedLocation(process memory.Process, modules []memory.Module, module memory.Module, address uint64) (definition.Location, error) {
	hash, err := process.ModuleHash(module)
	return definition.Location{Module: moduleName(modules, module), Hash: hash, Offset: int64(address - module.Base)}, err
}
