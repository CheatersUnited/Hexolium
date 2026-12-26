package memory

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
)

const (
	codeWindow        = 48
	maximumHits       = 1000
	writeAccess       = 1
	breakpointEnabled = 1
	accessShift       = 16
	lengthShift       = 18
)

var (
	breakpointLengths   = map[int]uint64{1: 0, 2: 1, 4: 3, 8: 2}
	errProcessHasExited = errors.New("process has exited")
)

type Access struct {
	NextInstruction uint64            `json:"nextInstruction"`
	Module          string            `json:"module,omitempty"`
	ModuleOffset    uint64            `json:"moduleOffset,omitempty"`
	Count           int               `json:"count"`
	Registers       map[string]uint64 `json:"registers"`
	Before          []byte            `json:"before,omitempty"`
	After           []byte            `json:"after,omitempty"`
}

func breakpointControl(process Process, address uint64, size int) (uint64, error) {
	length, ok := breakpointLengths[size]
	if !ok || size > process.PointerSize() || address%uint64(size) != 0 {
		return 0, fmt.Errorf("cannot watch %d bytes at %#x", size, address)
	}

	return breakpointEnabled | writeAccess<<accessShift | length<<lengthShift, nil
}

func describeAccesses(process Process, found map[uint64]*Access) []Access {
	modules, _ := process.Modules()
	accesses := make([]Access, 0, len(found))
	for _, access := range found {
		for _, module := range modules {
			if access.NextInstruction >= module.Base && access.NextInstruction < module.Base+module.Size {
				access.Module = module.Name
				access.ModuleOffset = access.NextInstruction - module.Base
			}
		}

		code := make([]byte, 2*codeWindow)
		if err := process.Read(access.NextInstruction-codeWindow, code); err == nil {
			access.Before = code[:codeWindow]
			access.After = code[codeWindow:]
		}

		accesses = append(accesses, *access)
	}

	slices.SortFunc(accesses, func(left, right Access) int { return cmp.Compare(right.Count, left.Count) })
	return accesses
}
