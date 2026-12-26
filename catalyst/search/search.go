package search

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
	"slices"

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
	Between   Comparison = "between"
)

type Process interface {
	memory.Process
	WritableRegions() ([]memory.Region, error)
}

type Condition struct {
	Comparison Comparison `json:"comparison"`
	Value      float64    `json:"value"`
	Maximum    float64    `json:"maximum,omitempty"`
}

type Match struct {
	Address uint64               `json:"address"`
	Value   float64              `json:"value"`
	Type    definition.ValueType `json:"type"`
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

func Start(process Process, valueType definition.ValueType, condition Condition) (*Search, error) {
	if valueType.Size() == 0 {
		return nil, fmt.Errorf("unknown value type %q", valueType)
	}

	if condition.Comparison != Exact && condition.Comparison != Between && condition.Comparison != Unknown {
		return nil, errors.New("a new search needs an exact value, a range or an unknown value")
	}

	regions, err := process.WritableRegions()
	if err != nil {
		return nil, err
	}

	search := &Search{process: process, valueType: valueType, alignment: min(valueType.Size(), maximumAlignment)}
	matches := search.matcher(condition)
	for _, region := range regions {
		for offset := uint64(0); offset < region.Size; offset += blockSize {
			search.add(region.Base+offset, min(blockSize, region.Size-offset), matches)
		}
	}

	return search, nil
}

func (search *Search) Next(condition Condition, keep bool) (*Search, error) {
	matches := search.matcher(condition)
	if matches == nil || condition.Comparison == Unknown {
		return nil, fmt.Errorf("unknown comparison %q", condition.Comparison)
	}

	size := search.valueType.Size()
	next := &Search{process: search.process, valueType: search.valueType, alignment: search.alignment}
	for position, current := range search.blocks {
		if !keep {
			search.blocks[position] = nil
		}

		content := make([]byte, len(current.content))
		if err := search.process.Read(current.base, content); err != nil {
			continue
		}

		narrowed := &block{base: current.base, content: content, candidates: slices.Clone(current.candidates), count: current.count}

		current.each(func(index int) bool {
			offset := index * search.alignment
			previous := search.valueType.Decode(current.content[offset : offset+size])
			value := search.valueType.Decode(content[offset : offset+size])
			if !isFinite(value) || !matches(previous, value) {
				narrowed.candidates[index/64] &^= 1 << (index % 64)
				narrowed.count--
			}

			return true
		})

		if narrowed.count > 0 {
			next.count += narrowed.count
			next.blocks = append(next.blocks, narrowed)
		}
	}

	return next, nil
}

func (search *Search) Size() int {
	size := 0
	for _, current := range search.blocks {
		size += len(current.content)
	}

	return size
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
				matches = append(matches, Match{Address: current.base + uint64(offset), Value: value, Type: search.valueType})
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
		if isFinite(value) && matches(value, value) {
			created.candidates[index/64] |= 1 << (index % 64)
			created.count++
		}
	}

	if created.count > 0 {
		search.blocks = append(search.blocks, created)
		search.count += created.count
	}
}

func (search *Search) matcher(condition Condition) func(previous, current float64) bool {
	number := condition.Value
	switch condition.Comparison {
	case Exact:
		if search.valueType == definition.Float32 || search.valueType == definition.Float64 {
			return func(_, current float64) bool { return math.Abs(current-number) < 1 }
		}

		return func(_, current float64) bool { return current == number }
	case Between:
		return func(_, current float64) bool { return current >= number && current <= condition.Maximum }
	case Unknown:
		return func(_, _ float64) bool { return true }
	case Changed:
		return func(previous, current float64) bool { return current != previous }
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

func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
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
