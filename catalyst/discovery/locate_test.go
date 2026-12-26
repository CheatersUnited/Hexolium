package discovery

import (
	"errors"
	"reflect"
	"testing"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/engine"
)

const playerCode = "55 8B EC 8B 0D 40 20 40 00 85 C9 74 05 E8 10 00 00 00 5D C3"

func TestLocateValue(t *testing.T) {
	for name, test := range map[string]struct {
		code  string
		place Place
		fixed []bool
	}{
		"referenced by code": {playerCode, Place{Module: "GAME.EXE", Address: 0x2040, Pointers: []int64{0x30, 0x2c4}}, []bool{false, true}},
		"without module":     {playerCode, Place{Address: staticBase + 0x40, Pointers: []int64{0x30, 0x2c4}}, []bool{false, true}},
		"without reference":  {"90", Place{Module: "game.exe", Address: 0x2040, Pointers: []int64{0x30, 0x2c4}}, []bool{true}},
		"current address":    {playerCode, Place{Address: health}, []bool{false}},
		"current pointer":    {playerCode, Place{Address: heapBase + 0x1000 + 0x30, Pointers: []int64{0x2c4}}, []bool{false}},
	} {
		t.Run(name, func(t *testing.T) {
			process := newProcess(t, 4, test.code)
			found, err := LocateValue(process, test.place, definition.Int32)
			if err != nil || len(found) != len(test.fixed) {
				t.Fatalf("found %+v, %v", found, err)
			}

			for index, value := range found {
				if value.Location.Fixed() != test.fixed[index] || value.Default != 100 || !reflect.DeepEqual(value.Pointers, []int64{0x30, 0x2c4}) {
					t.Fatalf("unexpected value %+v", value)
				}

				cheat := definition.Cheat{ID: "health", Name: "Health", Value: &value}
				if err := definition.ValidateCheats([]definition.Cheat{cheat}); err != nil {
					t.Fatal(err)
				}

				running, err := engine.New(process, []definition.Cheat{cheat})
				if err != nil {
					t.Fatal(err)
				}

				if state := running.States()[0]; state.Value == nil || *state.Value != 100 {
					t.Fatalf("the cheat does not read the health: %+v", state)
				}

				running.Close()
			}
		})
	}
}

func TestLocateValueExplainsProblems(t *testing.T) {
	process := newProcess(t, 4, playerCode)
	if _, err := LocateValue(process, Place{Module: "other.dll", Address: 4}, definition.Int32); err == nil {
		t.Fatal("a missing module was accepted")
	}

	if _, err := LocateValue(process, Place{Address: 0x7000}, definition.Int32); !errors.Is(err, errUnreadable) {
		t.Fatalf("unexpected problem %v", err)
	}

	if _, err := LocateValue(process, Place{Address: health, StaticOnly: true}, definition.Int32); !errors.Is(err, errDynamic) {
		t.Fatalf("unexpected problem %v", err)
	}

	if _, err := LocateValue(process, Place{Address: heapBase + 0x7000}, definition.Int32); !errors.Is(err, ErrNoPath) {
		t.Fatalf("unexpected problem %v", err)
	}
}

func TestLocateCode(t *testing.T) {
	process := newProcess(t, 4, "8B 45 08 8B 0D 40 20 40 00 29 41 10 5D C2 04 00")
	patch, err := LocateCode(process, Place{Module: "game.exe", Address: 0x109}, 3)
	if err != nil || patch.Location.Fixed() || !reflect.DeepEqual([]byte(patch.Original), []byte{0x29, 0x41, 0x10}) {
		t.Fatalf("unexpected patch %+v, %v", patch, err)
	}

	process.regions[codeBase] = make([]byte, 0x2000)
	patch, err = LocateCode(process, Place{Address: codeBase + 0x109}, 3)
	if err != nil || !patch.Location.Fixed() || patch.Location.Offset != 0x109 {
		t.Fatalf("unexpected patch %+v, %v", patch, err)
	}

	if _, err := LocateCode(process, Place{Address: heapBase}, 3); !errors.Is(err, errOutside) {
		t.Fatalf("unexpected problem %v", err)
	}
}
