package search

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/memory"
)

const base = 0x10000

type fakeProcess struct {
	memory.Process
	content []byte
}

func (process *fakeProcess) WritableRegions() ([]memory.Region, error) {
	return []memory.Region{{Base: base, Size: uint64(len(process.content))}}, nil
}

func (process *fakeProcess) Read(address uint64, content []byte) error {
	if address < base || address+uint64(len(content)) > base+uint64(len(process.content)) {
		return errors.New("address is not mapped")
	}

	copy(content, process.content[address-base:])
	return nil
}

func (process *fakeProcess) set(offset int, value uint32) {
	binary.LittleEndian.PutUint32(process.content[offset:], value)
}

func TestSearchNarrowsAcrossBlocks(t *testing.T) {
	process := &fakeProcess{content: make([]byte, blockSize+400)}
	target := blockSize + 396
	process.set(8, 100)
	process.set(target, 100)
	search, err := Start(process, definition.Int32, Condition{Comparison: Between, Value: 100, Maximum: 100})
	if err != nil || search.Count() != 2 {
		t.Fatalf("unexpected first result %d, %v", search.Count(), err)
	}

	process.set(target, 90)
	first := search
	search, err = first.Next(Condition{Comparison: Decreased}, true)
	if err != nil {
		t.Fatal(err)
	}

	if kept := first.Matches(10); len(kept) != 2 || kept[1].Value != 100 || first.Size() <= search.Size() {
		t.Fatalf("the previous step was changed: %+v", kept)
	}

	matches := search.Matches(10)
	if search.Count() != 1 || len(matches) != 1 || matches[0] != (Match{Address: base + uint64(target), Value: 90, Type: definition.Int32}) {
		t.Fatalf("unexpected matches %+v", matches)
	}
}

func TestUnknownSearchComparesWithThePreviousStep(t *testing.T) {
	process := &fakeProcess{content: make([]byte, 256)}
	search, err := Start(process, definition.Uint32, Condition{Comparison: Unknown})
	if err != nil || search.Count() != 64 {
		t.Fatalf("unexpected first result %d, %v", search.Count(), err)
	}

	for _, step := range []struct {
		value      uint32
		comparison Comparison
	}{{5, Increased}, {5, Unchanged}, {3, Changed}, {2, Decreased}, {2, Exact}} {
		process.set(40, step.value)
		if search, err = search.Next(Condition{Comparison: step.comparison, Value: 2}, false); err != nil {
			t.Fatal(err)
		}
	}

	if matches := search.Matches(10); len(matches) != 1 || matches[0].Address != base+40 {
		t.Fatalf("unexpected matches %+v", matches)
	}

	if _, err := search.Next(Condition{Comparison: Unknown}, true); err == nil {
		t.Fatal("expected unknown to be refused as a next step")
	}
}

func TestSearchDropsInfiniteValues(t *testing.T) {
	process := &fakeProcess{content: make([]byte, 64)}
	search, err := Start(process, definition.Float32, Condition{Comparison: Unknown})
	if err != nil {
		t.Fatal(err)
	}

	process.set(8, math.Float32bits(float32(math.Inf(1))))
	process.set(12, math.Float32bits(5))
	if search, err = search.Next(Condition{Comparison: Increased}, false); err != nil {
		t.Fatal(err)
	}

	if matches := search.Matches(10); len(matches) != 1 || matches[0].Value != 5 {
		t.Fatalf("unexpected matches %+v", matches)
	}
}
