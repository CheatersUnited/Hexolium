package discovery

import (
	"bytes"
	"strings"

	"golang.org/x/arch/x86/x86asm"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/memory"
)

const emptyInstruction = 0x90

type Writer struct {
	Code  string            `json:"code"`
	Count int               `json:"count"`
	Patch *definition.Patch `json:"patch,omitempty"`
}

func DescribeWriters(process memory.Process, accesses []memory.Access) ([]Writer, error) {
	modules, err := process.Modules()
	if err != nil {
		return nil, err
	}

	images := map[uint64]*image{}
	writers := make([]Writer, 0, len(accesses))
	for _, access := range accesses {
		writer := Writer{Count: access.Count}
		if module, ok := findModule(modules, access.NextInstruction); ok {
			if images[module.Base] == nil {
				if images[module.Base], err = loadImage(process, module, modules); err != nil {
					return nil, err
				}
			}

			images[module.Base].describe(access.NextInstruction, &writer)
		}

		writers = append(writers, writer)
	}

	return writers, nil
}

func (image *image) describe(next uint64, writer *Writer) {
	current, position, ok := image.section(next - 1)
	if !ok {
		return
	}

	start, instruction, ok := instructionAround(current.content, position, image.mode)
	if !ok || start+instruction.Len != position+1 {
		return
	}

	writer.Code = strings.ToLower(x86asm.IntelSyntax(instruction, current.base+uint64(start), nil))
	if _, writesMemory := instruction.Args[0].(x86asm.Mem); !writesMemory {
		return
	}

	text, ok := image.signature(current, start)
	if !ok {
		return
	}

	writer.Patch = &definition.Patch{
		Location:    definition.Location{Module: moduleName(image.modules, image.module), Signature: text},
		Original:    bytes.Clone(current.content[start : start+instruction.Len]),
		Replacement: bytes.Repeat([]byte{emptyInstruction}, instruction.Len),
	}
}
