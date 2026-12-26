package engine

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/memory"
)

const imageBase = 0x400000

type fakeProcess struct {
	mutex   sync.Mutex
	content []byte
}

func (process *fakeProcess) PointerSize() int {
	return 4
}

func (process *fakeProcess) Modules() ([]memory.Module, error) {
	return []memory.Module{{Name: "example.exe", Base: imageBase, Size: uint64(len(process.content))}}, nil
}

func (process *fakeProcess) ModuleHash(memory.Module) (string, error) {
	return strings.Repeat("ab", 32), nil
}

func (process *fakeProcess) ReadableRegions(module memory.Module) ([]memory.Region, error) {
	return []memory.Region{{Base: module.Base, Size: module.Size}}, nil
}

func (process *fakeProcess) Read(address uint64, content []byte) error {
	process.mutex.Lock()
	defer process.mutex.Unlock()
	if address < imageBase || address+uint64(len(content)) > imageBase+uint64(len(process.content)) {
		return errors.New("address is not mapped")
	}

	copy(content, process.content[address-imageBase:])
	return nil
}

func (process *fakeProcess) Write(address uint64, content []byte) error {
	process.mutex.Lock()
	defer process.mutex.Unlock()
	copy(process.content[address-imageBase:], content)
	return nil
}

func (process *fakeProcess) WriteCode(address uint64, content []byte) error {
	return process.Write(address, content)
}

func (process *fakeProcess) integer(offset uint64) uint32 {
	content := make([]byte, 4)
	process.Read(imageBase+offset, content)
	return binary.LittleEndian.Uint32(content)
}

func (process *fakeProcess) setInteger(offset uint64, value uint32) {
	process.Write(imageBase+offset, binary.LittleEndian.AppendUint32(nil, value))
}

func newFakeProcess() *fakeProcess {
	process := &fakeProcess{content: make([]byte, 0x200)}
	copy(process.content[0x40:], []byte{0xA1, 0x00, 0x01, 0x40, 0x00, 0x83, 0x68, 0x10, 0x07, 0xC3})
	process.setInteger(0x100, imageBase+0x140)
	process.setInteger(0x150, 100)
	return process
}

func patchCheat() definition.Cheat {
	return definition.Cheat{ID: "patch", Patch: &definition.Patch{
		Location:    definition.Location{Signature: "A1 ?? ?? ?? ?? 83 68 10 07 C3", Offset: 5},
		Original:    []byte{0x83, 0x68, 0x10, 0x07},
		Replacement: []byte{0x90, 0x90, 0x90, 0x90},
	}}
}

func healthCheat() definition.Cheat {
	return definition.Cheat{ID: "health", Value: &definition.Value{
		Location:   definition.Location{Signature: "A1 ?? ?? ?? ?? 83 68 10 07 C3", Offset: 1},
		Resolution: definition.Absolute,
		Pointers:   []int64{0x10},
		Type:       definition.Int32,
		Mode:       definition.Freeze,
		Default:    500,
	}}
}

func start(t *testing.T, process memory.Process, cheats ...definition.Cheat) *Engine {
	t.Helper()
	engine, err := New(process, cheats)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { engine.Close() })
	return engine
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("condition was not reached")
		}

		time.Sleep(5 * time.Millisecond)
	}
}

func TestCloseRestoresPatchedCode(t *testing.T) {
	process := newFakeProcess()
	original := bytes.Clone(process.content)
	engine := start(t, process, patchCheat())
	if err := engine.Enable("patch", nil); err != nil {
		t.Fatal(err)
	}

	if bytes.Equal(process.content, original) {
		t.Fatal("patch was not applied")
	}

	if err := engine.Close(); err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(process.content, original) {
		t.Fatal("original code was not restored")
	}
}

func TestPatchRefusesUnexpectedCode(t *testing.T) {
	process := newFakeProcess()
	engine := start(t, process, patchCheat())
	process.Write(imageBase+0x45, []byte{0xCC})
	if err := engine.Enable("patch", nil); err == nil {
		t.Fatal("expected changed code to be refused")
	}
}

func TestFreezeFollowsMovingPointers(t *testing.T) {
	process := newFakeProcess()
	engine := start(t, process, healthCheat())
	if err := engine.Enable("health", nil); err != nil {
		t.Fatal(err)
	}

	waitFor(t, func() bool { return process.integer(0x150) == 500 })
	process.setInteger(0x100, 0)
	waitFor(t, func() bool { return engine.States()[0].Problem != "" })
	process.setInteger(0x100, imageBase+0x180)
	waitFor(t, func() bool { return process.integer(0x190) == 500 })
	if problem := engine.States()[0].Problem; problem != "" {
		t.Fatalf("problem was not cleared: %s", problem)
	}

	if err := engine.Disable("health"); err != nil {
		t.Fatal(err)
	}

	process.setInteger(0x190, 3)
	time.Sleep(3 * freezeInterval)
	if process.integer(0x190) != 3 {
		t.Fatal("disabled cheat is still writing")
	}
}

func TestRefreshFindsLateSignatures(t *testing.T) {
	process := newFakeProcess()
	code := bytes.Clone(process.content[0x40:0x4A])
	process.Write(imageBase+0x40, make([]byte, len(code)))
	engine := start(t, process, patchCheat())
	if engine.States()[0].Available || engine.Enable("patch", nil) == nil {
		t.Fatal("cheat must not be available before its code exists")
	}

	process.Write(imageBase+0x40, code)
	if err := engine.Refresh(); err != nil {
		t.Fatal(err)
	}

	if !engine.States()[0].Available {
		t.Fatal("cheat was not found after the refresh")
	}
}

func TestAmbiguousSignatureIsUnavailable(t *testing.T) {
	process := newFakeProcess()
	copy(process.content[0x80:], process.content[0x40:0x4A])
	engine := start(t, process, patchCheat())
	if state := engine.States()[0]; state.Available || state.Problem != "signature is ambiguous" {
		t.Fatalf("unexpected state %+v", state)
	}
}

func TestFixedLocationsBelongToOneVersion(t *testing.T) {
	process := newFakeProcess()
	current := healthCheat()
	current.Value.Location = definition.Location{Hash: strings.Repeat("ab", 32), Offset: 0x100}
	current.Value.Resolution = definition.Direct
	other := healthCheat()
	other.ID = "other"
	other.Value.Location = definition.Location{Hash: strings.Repeat("cd", 32), Offset: 0x100}
	states := start(t, process, current, other).States()
	if states[0].Value == nil || *states[0].Value != 100 {
		t.Fatalf("the fixed location was not found: %+v", states[0])
	}

	if states[1].Available || !strings.Contains(states[1].Problem, "another version") {
		t.Fatalf("a location of another version was used: %+v", states[1])
	}
}

func TestRelativeResolution(t *testing.T) {
	process := newFakeProcess()
	copy(process.content[0x60:], []byte{0xC7, 0x05, 0x96, 0x00, 0x00, 0x00, 0x2A, 0x00, 0x00, 0x00})
	process.setInteger(0x100, 1234)
	engine := start(t, process, definition.Cheat{ID: "relative", Value: &definition.Value{
		Location:      definition.Location{Signature: "C7 05 ?? ?? ?? ?? 2A 00 00 00", Offset: 2},
		Resolution:    definition.Relative,
		TrailingBytes: 4,
		Type:          definition.Int32,
		Mode:          definition.Set,
	}})
	if state := engine.States()[0]; state.Value == nil || *state.Value != 1234 {
		t.Fatalf("unexpected state %+v", state)
	}
}

func TestCheatsAtTheSamePlaceExcludeEachOther(t *testing.T) {
	process := newFakeProcess()
	otherPatch, otherHealth := patchCheat(), healthCheat()
	otherPatch.ID, otherHealth.ID = "other-patch", "other-health"
	otherPatch.Patch.Location.Offset, otherPatch.Patch.Original, otherPatch.Patch.Replacement = 8, []byte{0x07}, []byte{0x00}
	engine := start(t, process, patchCheat(), otherPatch, healthCheat(), otherHealth)
	for _, pair := range [][2]string{{"patch", "other-patch"}, {"health", "other-health"}} {
		if err := engine.Enable(pair[0], nil); err != nil {
			t.Fatal(err)
		}

		if err := engine.Enable(pair[0], nil); err != nil {
			t.Fatalf("%s blocks itself: %v", pair[0], err)
		}

		if err := engine.Enable(pair[1], nil); err == nil {
			t.Fatalf("%s was switched on together with %s", pair[1], pair[0])
		}

		if err := engine.Disable(pair[0]); err != nil {
			t.Fatal(err)
		}

		if err := engine.Enable(pair[1], nil); err != nil {
			t.Fatal(err)
		}
	}
}
