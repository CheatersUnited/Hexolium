package discovery

import (
	"cmp"
	"encoding/binary"
	"runtime"
	"slices"
	"sync"

	"golang.org/x/arch/x86/x86asm"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/memory"
	"github.com/CheatersUnited/Hexolium/catalyst/search"
)

const (
	blockSize           = 1 << 20
	pageShift           = 12
	filterSize          = 1 << 22
	maximumOffset       = 0x1000
	maximumDepth        = 6
	maximumNodes        = 40000
	maximumPaths        = 20000
	maximumStarts       = 4000
	maximumReferences   = 6
	maximumSuggestions  = 60
	suggestionsPerStart = 6
	maximumWorkers      = 6
)

type node struct {
	address uint64
	offset  int64
	next    *node
}

type path struct {
	start    uint64
	pointers []int64
	distance int64
}

type reference struct {
	location      definition.Location
	resolution    definition.Resolution
	trailingBytes int64
}

type targetSet struct {
	nodes  []*node
	filter []uint64
}

func FindPaths(process search.Process, address uint64, valueType definition.ValueType) ([]definition.Value, error) {
	modules, err := process.Modules()
	if err != nil {
		return nil, err
	}

	paths, err := findPaths(process, modules, address)
	if err != nil {
		return nil, err
	}

	references, err := findReferences(process, modules, paths)
	if err != nil {
		return nil, err
	}

	suggestions := []definition.Value{}
	used := map[uint64]int{}
	for _, current := range paths {
		found, ok := references[current.start]
		if !ok || used[current.start] >= suggestionsPerStart {
			continue
		}

		used[current.start]++
		suggestions = append(suggestions, definition.Value{
			Location:      found.location,
			Resolution:    found.resolution,
			TrailingBytes: found.trailingBytes,
			Pointers:      current.pointers,
			Type:          valueType,
			Mode:          definition.Freeze,
		})

		if len(suggestions) == maximumSuggestions {
			break
		}
	}

	return suggestions, nil
}

func findPaths(process search.Process, modules []memory.Module, address uint64) ([]path, error) {
	if _, ok := findModule(modules, address); ok {
		return []path{{start: address}}, nil
	}

	regions, err := process.WritableRegions()
	if err != nil {
		return nil, err
	}

	var paths []path
	visited := map[uint64]bool{}
	level := []*node{{address: address}}
	for depth := 0; depth < maximumDepth && len(level) > 0 && len(paths) < maximumPaths; depth++ {
		var next []*node
		for _, found := range findPointers(process, regions, newTargetSet(level)) {
			if _, ok := findModule(modules, found.address); ok {
				paths = append(paths, found.path())
			} else if !visited[found.address] {
				visited[found.address] = true
				next = append(next, found)
			}
		}

		slices.SortFunc(next, func(left, right *node) int {
			return cmp.Or(cmp.Compare(left.offset, right.offset), cmp.Compare(left.address, right.address))
		})
		level = next[:min(len(next), maximumNodes)]
	}

	slices.SortFunc(paths, func(left, right path) int {
		_, leftIsForeign := foreign(modules, left.start)
		_, rightIsForeign := foreign(modules, right.start)
		if leftIsForeign != rightIsForeign {
			if leftIsForeign {
				return 1
			}

			return -1
		}

		return cmp.Or(
			cmp.Compare(len(left.pointers), len(right.pointers)),
			cmp.Compare(left.distance, right.distance),
			cmp.Compare(left.start, right.start),
		)
	})

	return paths, nil
}

func findPointers(process search.Process, regions []memory.Region, targets targetSet) []*node {
	blocks := make(chan memory.Region)
	var mutex sync.Mutex
	var found []*node
	var workers sync.WaitGroup
	for range max(1, min(runtime.NumCPU()/2, maximumWorkers)) {
		workers.Go(func() {
			content := make([]byte, blockSize)
			for block := range blocks {
				current := content[:block.Size]
				if process.Read(block.Base, current) != nil {
					continue
				}

				if matches := targets.match(block.Base, current, process.PointerSize()); len(matches) > 0 {
					mutex.Lock()
					found = append(found, matches...)
					mutex.Unlock()
				}
			}
		})
	}

	for _, region := range regions {
		for offset := uint64(0); offset < region.Size; offset += blockSize {
			blocks <- memory.Region{Base: region.Base + offset, Size: min(blockSize, region.Size-offset)}
		}
	}

	close(blocks)
	workers.Wait()
	return found
}

func newTargetSet(nodes []*node) targetSet {
	set := targetSet{nodes: slices.Clone(nodes), filter: make([]uint64, filterSize/64)}
	slices.SortFunc(set.nodes, func(left, right *node) int { return cmp.Compare(left.address, right.address) })
	for _, current := range set.nodes {
		for page := (current.address - maximumOffset) >> pageShift; page <= current.address>>pageShift; page++ {
			set.filter[page%filterSize/64] |= 1 << (page % 64)
		}
	}

	return set
}

func (set targetSet) match(base uint64, content []byte, pointerSize int) []*node {
	var found []*node
	for offset := 0; offset+pointerSize <= len(content); offset += pointerSize {
		var pointer uint64
		if pointerSize == 4 {
			pointer = uint64(binary.LittleEndian.Uint32(content[offset:]))
		} else {
			pointer = binary.LittleEndian.Uint64(content[offset:])
		}

		page := pointer >> pageShift
		if pointer == 0 || set.filter[page%filterSize/64]&(1<<(page%64)) == 0 {
			continue
		}

		index, _ := slices.BinarySearchFunc(set.nodes, pointer, func(current *node, address uint64) int {
			return cmp.Compare(current.address, address)
		})
		if index < len(set.nodes) && set.nodes[index].address-pointer <= maximumOffset {
			target := set.nodes[index]
			found = append(found, &node{address: base + uint64(offset), offset: int64(target.address - pointer), next: target})
		}
	}

	return found
}

func (start *node) path() path {
	created := path{start: start.address}
	for current := start; current.next != nil; current = current.next {
		created.pointers = append(created.pointers, current.offset)
		created.distance += current.offset
	}

	return created
}

func foreign(modules []memory.Module, address uint64) (memory.Module, bool) {
	module, _ := findModule(modules, address)
	return module, module.Base != modules[0].Base
}

func findReferences(process memory.Process, modules []memory.Module, paths []path) (map[uint64]reference, error) {
	starts := map[uint64]map[uint64]bool{}
	count := 0
	for _, current := range paths {
		module, _ := findModule(modules, current.start)
		if starts[module.Base] == nil {
			starts[module.Base] = map[uint64]bool{}
		}

		if !starts[module.Base][current.start] {
			starts[module.Base][current.start] = true
			count++
		}

		if count == maximumStarts {
			break
		}
	}

	references := map[uint64]reference{}
	for _, module := range modules {
		if len(starts[module.Base]) == 0 {
			continue
		}

		loaded, err := loadImage(process, module, modules)
		if err != nil {
			continue
		}

		loaded.findReferences(starts[module.Base], references)
	}

	return references, nil
}

func (image *image) findReferences(starts map[uint64]bool, references map[uint64]reference) {
	lowest, highest := ^uint64(0), uint64(0)
	for start := range starts {
		lowest, highest = min(lowest, start), max(highest, start)
	}

	attempts := map[uint64]int{}
	for _, current := range image.sections {
		for position := 1; position+displacementSize <= len(current.content); position++ {
			number := binary.LittleEndian.Uint32(current.content[position:])
			start := uint64(number)
			if image.mode == 64 {
				start = current.base + uint64(position) + displacementSize + uint64(int64(int32(number)))
			}

			if start+displacementSize < lowest || start > highest {
				continue
			}

			for trailing := range uint64(displacementSize + 1) {
				candidate := start + trailing
				if (trailing > 0 && image.mode == 32) || !starts[candidate] || attempts[candidate] >= maximumReferences {
					continue
				}

				if _, known := references[candidate]; known {
					continue
				}

				if created, ok := image.reference(current, position, candidate, int64(trailing)); ok {
					attempts[candidate]++
					if text, ok := image.signature(current, position-int(created.location.Offset)); ok {
						created.location.Signature = text
						references[candidate] = created
					}
				}
			}
		}
	}
}

func (image *image) reference(current section, position int, address uint64, trailing int64) (reference, bool) {
	start, instruction, ok := instructionAround(current.content, position, image.mode)
	if !ok || start == position {
		return reference{}, false
	}

	created := reference{
		location:      definition.Location{Module: moduleName(image.modules, image.module), Offset: int64(position - start)},
		resolution:    definition.Relative,
		trailingBytes: trailing,
	}
	if image.mode == 64 {
		matches := instruction.PCRel == displacementSize && start+instruction.PCRelOff == position &&
			start+instruction.Len == position+displacementSize+int(trailing)
		return created, matches
	}

	created.resolution = definition.Absolute
	return created, start+instruction.Len >= position+displacementSize && slices.ContainsFunc(instruction.Args[:], func(argument x86asm.Arg) bool {
		operand, ok := argument.(x86asm.Mem)
		return ok && uint64(uint32(operand.Disp)) == address
	})
}
