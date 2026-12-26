package discovery

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/engine"
	"github.com/CheatersUnited/Hexolium/catalyst/memory"
)

const (
	codeBase   = 0x400000
	staticBase = 0x402000
	heapBase   = 0x10000000
	health     = heapBase + 0x3000 + 0x2c4
)

type fakeProcess struct {
	pointerSize int
	regions     map[uint64][]byte
}

func (process *fakeProcess) PointerSize() int { return process.pointerSize }

func (process *fakeProcess) Modules() ([]memory.Module, error) {
	return []memory.Module{{Name: "game.exe", Base: codeBase, Size: 0x3000}}, nil
}

func (process *fakeProcess) ModuleHash(memory.Module) (string, error) {
	return strings.Repeat("ab", 32), nil
}

func (process *fakeProcess) ReadableRegions(memory.Module) ([]memory.Region, error) {
	return []memory.Region{{Base: codeBase, Size: 0x2000}, {Base: staticBase, Size: 0x1000}}, nil
}

func (process *fakeProcess) WritableRegions() ([]memory.Region, error) {
	return []memory.Region{{Base: staticBase, Size: 0x1000}, {Base: heapBase, Size: 0x8000}}, nil
}

func (process *fakeProcess) access(address uint64, size int) ([]byte, error) {
	for base, content := range process.regions {
		if address >= base && address+uint64(size) <= base+uint64(len(content)) {
			return content[address-base:][:size], nil
		}
	}

	return nil, errors.New("address is not mapped")
}

func (process *fakeProcess) Read(address uint64, content []byte) error {
	stored, err := process.access(address, len(content))
	copy(content, stored)
	return err
}

func (process *fakeProcess) Write(address uint64, content []byte) error {
	stored, err := process.access(address, len(content))
	copy(stored, content)
	return err
}

func (process *fakeProcess) WriteCode(address uint64, content []byte) error {
	return process.Write(address, content)
}

func (process *fakeProcess) point(t *testing.T, address, target uint64) {
	t.Helper()
	content := binary.LittleEndian.AppendUint64(nil, target)
	if err := process.Write(address, content[:process.pointerSize]); err != nil {
		t.Fatal(err)
	}
}

func newProcess(t *testing.T, pointerSize int, code string) *fakeProcess {
	t.Helper()
	process := &fakeProcess{pointerSize: pointerSize, regions: map[uint64][]byte{
		codeBase:   make([]byte, 0x2000),
		staticBase: make([]byte, 0x1000),
		heapBase:   make([]byte, 0x8000),
	}}
	decoded, err := hex.DecodeString(strings.ReplaceAll(code, " ", ""))
	if err != nil {
		t.Fatal(err)
	}

	for index := range process.regions[codeBase] {
		process.regions[codeBase][index] = []byte{0x90, 0x50, 0x58, 0x40}[rand.IntN(4)]
	}

	copy(process.regions[codeBase][0x100:], decoded)
	process.point(t, staticBase+0x40, heapBase+0x1000)
	process.point(t, heapBase+0x1000+0x30, heapBase+0x3000)
	if err := process.Write(health, []byte{100, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}

	return process
}

func TestFindPathsCreatesWorkingCheats(t *testing.T) {
	for name, test := range map[string]struct {
		pointerSize int
		code        string
		signature   string
	}{
		"32 bit":                     {4, "55 8B EC 8B 0D 40 20 40 00 85 C9 74 05 E8 10 00 00 00 5D C3", "8B 0D ?? ?? ?? ?? 85 C9 74 05"},
		"64 bit":                     {8, "48 83 EC 28 48 8B 05 35 1F 00 00 48 85 C0 74 05 E8 10 00 00 00 C3", "48 8B 05 ?? ?? ?? ?? 48 85 C0 74 05"},
		"64 bit with trailing bytes": {8, "48 83 EC 28 83 3D 35 1F 00 00 00 48 85 C0 74 05 C3", "83 3D ?? ?? ?? ?? 00 48 85 C0"},
	} {
		t.Run(name, func(t *testing.T) {
			process := newProcess(t, test.pointerSize, test.code)
			if strings.Contains(name, "trailing") {
				binary.LittleEndian.PutUint32(process.regions[codeBase][0x106:], staticBase+0x40-(codeBase+0x10B))
			}

			found, err := FindPaths(process, health, definition.Int32)
			if err != nil || len(found) != 1 {
				t.Fatalf("found %+v, %v", found, err)
			}

			if !reflect.DeepEqual(found[0].Pointers, []int64{0x30, 0x2c4}) || !strings.HasPrefix(found[0].Location.Signature, test.signature) {
				t.Fatalf("unexpected cheat %+v", found[0])
			}

			running, err := engine.New(process, []definition.Cheat{{ID: "health", Name: "Health", Value: &found[0]}})
			if err != nil {
				t.Fatal(err)
			}

			defer running.Close()
			if state := running.States()[0]; state.Value == nil || *state.Value != 100 {
				t.Fatalf("the cheat does not read the health: %+v", state)
			}
		})
	}
}

func TestDescribeWritersCreatesAPatch(t *testing.T) {
	process := newProcess(t, 4, "8B 45 08 8B 0D 40 20 40 00 29 41 10 5D C2 04 00")
	writers, err := DescribeWriters(process, []memory.Access{{NextInstruction: codeBase + 0x10C, Count: 3}, {NextInstruction: 5, Count: 1}})
	if err != nil {
		t.Fatal(err)
	}

	patch := writers[0].Patch
	if patch == nil || !reflect.DeepEqual([]byte(patch.Original), []byte{0x29, 0x41, 0x10}) || writers[0].Count != 3 || writers[1].Patch != nil {
		t.Fatalf("unexpected writers %+v", writers)
	}

	if !strings.HasPrefix(patch.Location.Signature, "29 41 10 5D C2 04 00") || !strings.Contains(writers[0].Code, "sub") {
		t.Fatalf("unexpected patch %+v", writers[0])
	}
}
