package search

import (
	"errors"
	"fmt"
	"math"
	"math/bits"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/memory"
)

const (
	blockSize        = 1 << 20
	maximumAlignment = 4
)

type Comparison string

const (
	Exact     Comparison = "exact"
	Unknown   Comparison = "unknown"
	Changed   Comparison = "changed"
	Unchanged Comparison = "unchanged"
	Increased Comparison = "increased"
	Decreased Comparison = "decreased"
)

type Process interface {
	memory.Process
	WritableRegions() ([]memory.Region, error)
}

type Match struct {
	Address uint64  `json:"address"`
	Value   float64 `json:"value"`
}

type Search struct {
	process   Process
	valueType definition.ValueType
	alignment int
	blocks    []*block
	count     int
}

type block struct {
	base       uint64
	content    []byte
	candidates []uint64
	count      int
}

func Start(process Process, valueType definition.ValueType, comparison Comparison, number float64) (*Search, error) {
	if valueType.Size() == 0 {
		return nil, fmt.Errorf("unknown value type %q", valueType)
	}

	if comparison != Exact && comparison != Unknown {
		return nil, errors.New("a new search needs an exact or an unknown value")
	}

	regions, err := process.WritableRegions()
	if err != nil {
		return nil, err
	}

	search := &Search{process: process, valueType: valueType, alignment: min(valueType.Size(), maximumAlignment)}
	matches := search.matcher(comparison, number)
	for _, region := range regions {
		for offset := uint64(0); offset < region.Size; offset += blockSize {
			search.add(region.Base+offset, min(blockSize, region.Size-offset), matches)
		}
	}

	return search, nil
}

func (search *Search) Next(comparison Comparison, number float64) error {
	matches := search.matcher(comparison, number)
	if matches == nil || comparison == Unknown {
		return fmt.Errorf("unknown comparison %q", comparison)
	}

	size := search.valueType.Size()
	remaining := search.blocks[:0]
	search.count = 0
	for _, current := range search.blocks {
		content := make([]byte, len(current.content))
		if err := search.process.Read(current.base, content); err != nil {
			continue
		}

		current.each(func(index int) bool {
			offset := index * search.alignment
			previous := search.valueType.Decode(current.content[offset : offset+size])
			if !matches(previous, search.valueType.Decode(content[offset:offset+size])) {
				current.candidates[index/64] &^= 1 << (index % 64)
				current.count--
			}

			return true
		})

		if current.count > 0 {
			current.content = content
			search.count += current.count
			remaining = append(remaining, current)
		}
	}

	clear(search.blocks[len(remaining):])
	search.blocks = remaining
	return nil
}

func (search *Search) Count() int {
	return search.count
}

func (search *Search) Matches(limit int) []Match {
	matches := []Match{}
	size := search.valueType.Size()
	for _, current := range search.blocks {
		current.each(func(index int) bool {
			offset := index * search.alignment
			if len(matches) < limit {
				value := search.valueType.Decode(current.content[offset : offset+size])
				matches = append(matches, Match{Address: current.base + uint64(offset), Value: value})
			}

			return len(matches) < limit
		})

		if len(matches) >= limit {
			break
		}
	}

	return matches
}

func (search *Search) add(base, size uint64, matches func(previous, current float64) bool) {
	content := make([]byte, size)
	if err := search.process.Read(base, content); err != nil {
		return
	}

	valueSize := search.valueType.Size()
	total := (len(content)-valueSize)/search.alignment + 1
	if len(content) < valueSize {
		return
	}

	created := &block{base: base, content: content, candidates: make([]uint64, (total+63)/64)}
	for index := range total {
		offset := index * search.alignment
		value := search.valueType.Decode(content[offset : offset+valueSize])
		if matches(value, value) {
			created.candidates[index/64] |= 1 << (index % 64)
			created.count++
		}
	}

	if created.count > 0 {
		search.blocks = append(search.blocks, created)
		search.count += created.count
	}
}

func (search *Search) matcher(comparison Comparison, number float64) func(previous, current float64) bool {
	switch comparison {
	case Exact:
		if search.valueType == definition.Float32 || search.valueType == definition.Float64 {
			return func(_, current float64) bool { return math.Abs(current-number) < 1 }
		}

		return func(_, current float64) bool { return current == number }
	case Unknown:
		return func(_, current float64) bool { return !math.IsNaN(current) && !math.IsInf(current, 0) }
	case Changed:
		return func(previous, current float64) bool { return current != previous && !math.IsNaN(current) }
	case Unchanged:
		return func(previous, current float64) bool { return current == previous }
	case Increased:
		return func(previous, current float64) bool { return current > previous }
	case Decreased:
		return func(previous, current float64) bool { return current < previous }
	default:
		return nil
	}
}

func (block *block) each(visit func(index int) bool) {
	for word, candidates := range block.candidates {
		for candidates != 0 {
			if !visit(word*64 + bits.TrailingZeros64(candidates)) {
				return
			}

			candidates &= candidates - 1
		}
	}
}
