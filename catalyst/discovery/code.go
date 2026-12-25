package discovery

import (
	"encoding/binary"
	"fmt"
	"strings"

	"golang.org/x/arch/x86/x86asm"

	"github.com/CheatersUnited/Hexolium/catalyst/memory"
	"github.com/CheatersUnited/Hexolium/catalyst/signature"
)

const (
	decodeDistance         = 40
	longestInstruction     = 15
	displacementSize       = 4
	maximumSignatureLength = 96
	minimumSignatureBytes  = 8
)

type section struct {
	base    uint64
	content []byte
}

type image struct {
	module   memory.Module
	modules  []memory.Module
	sections []section
	mode     int
}

func loadImage(process memory.Process, module memory.Module, modules []memory.Module) (*image, error) {
	regions, err := process.ReadableRegions(module)
	if err != nil {
		return nil, err
	}

	loaded := &image{module: module, modules: modules, mode: process.PointerSize() * 8}
	for _, region := range regions {
		content := make([]byte, region.Size)
		if err := process.Read(region.Base, content); err != nil {
			return nil, err
		}

		loaded.sections = append(loaded.sections, section{base: region.Base, content: content})
	}

	return loaded, nil
}

func (image *image) section(address uint64) (section, int, bool) {
	for _, current := range image.sections {
		if address >= current.base && address < current.base+uint64(len(current.content)) {
			return current, int(address - current.base), true
		}
	}

	return section{}, 0, false
}

func (image *image) signature(current section, start int) (string, bool) {
	var fields []string
	known := 0
	for position := start; position-start < maximumSignatureLength; {
		instruction, ok := decode(current.content, position, image.mode)
		if !ok {
			return "", false
		}

		stable := image.stableBytes(current.content[position:position+instruction.Len], instruction)
		for index, isStable := range stable {
			if isStable {
				fields = append(fields, fmt.Sprintf("%02X", current.content[position+index]))
				known++
			} else {
				fields = append(fields, "??")
			}
		}

		position += instruction.Len
		if known >= minimumSignatureBytes {
			text := strings.TrimRight(strings.Join(fields, " "), " ?")
			if image.isUnique(text) {
				return text, true
			}
		}
	}

	return "", false
}

func (image *image) stableBytes(content []byte, instruction x86asm.Inst) []bool {
	stable := make([]bool, len(content))
	for index := range stable {
		stable[index] = true
	}

	hide := func(start, size int) {
		for index := start; index < start+size; index++ {
			stable[index] = false
		}
	}

	if instruction.PCRel == displacementSize {
		hide(instruction.PCRelOff, displacementSize)
	}

	pointerSize := image.mode / 8
	for index := 1; index+pointerSize <= len(content); index++ {
		padded := make([]byte, 8)
		copy(padded, content[index:index+pointerSize])
		if _, ok := findModule(image.modules, binary.LittleEndian.Uint64(padded)); ok {
			hide(index, pointerSize)
		}
	}

	return stable
}

func (image *image) isUnique(text string) bool {
	parsed, err := signature.Parse(text)
	if err != nil {
		return false
	}

	count := 0
	for _, current := range image.sections {
		if count += len(parsed.Find(current.content, 2-count)); count > 1 {
			return false
		}
	}

	return count == 1
}

func decode(content []byte, position, mode int) (x86asm.Inst, bool) {
	if position >= len(content) {
		return x86asm.Inst{}, false
	}

	instruction, err := x86asm.Decode(content[position:min(position+longestInstruction, len(content))], mode)
	return instruction, err == nil && instruction.Len > 0
}

func instructionAround(content []byte, position, mode int) (int, x86asm.Inst, bool) {
	votes := map[int]int{}
	for first := max(0, position-decodeDistance); first <= position; first++ {
		for current := first; current <= position; {
			instruction, ok := decode(content, current, mode)
			if !ok {
				break
			}

			if current+instruction.Len > position {
				votes[current]++
			}

			current += instruction.Len
		}
	}

	best := -1
	for start, count := range votes {
		if best < 0 || count > votes[best] || (count == votes[best] && start < best) {
			best = start
		}
	}

	if best < 0 {
		return 0, x86asm.Inst{}, false
	}

	instruction, ok := decode(content, best, mode)
	return best, instruction, ok
}

func findModule(modules []memory.Module, address uint64) (memory.Module, bool) {
	for _, module := range modules {
		if address >= module.Base && address < module.Base+module.Size {
			return module, true
		}
	}

	return memory.Module{}, false
}

func moduleName(modules []memory.Module, module memory.Module) string {
	if module.Base == modules[0].Base {
		return ""
	}

	return module.Name
}
