package memory

import (
	"encoding/binary"
	"errors"
)

var ErrNullPointer = errors.New("pointer is null")

type Module struct {
	Name string
	Base uint64
	Size uint64
}

type Region struct {
	Base uint64
	Size uint64
}

type Process interface {
	PointerSize() int
	Modules() ([]Module, error)
	ModuleHash(module Module) (string, error)
	ReadableRegions(module Module) ([]Region, error)
	Read(address uint64, content []byte) error
	Write(address uint64, content []byte) error
	WriteCode(address uint64, content []byte) error
}

func ReadPointer(process Process, address uint64) (uint64, error) {
	content := make([]byte, 8)
	if err := process.Read(address, content[:process.PointerSize()]); err != nil {
		return 0, err
	}

	pointer := binary.LittleEndian.Uint64(content)
	if pointer == 0 {
		return 0, ErrNullPointer
	}

	return pointer, nil
}
