package cheatengine

import (
	"reflect"
	"strings"
	"testing"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
)

func TestParseAddress(t *testing.T) {
	for text, expected := range map[string]Address{
		`"game.exe"+1A2B3C`:              {Module: "game.exe", Offset: 0x1a2b3c},
		`my-game 2.exe + 10 - 4`:         {Module: "my-game 2.exe", Offset: 0xc},
		`1F4A2C80`:                       {Offset: 0x1f4a2c80},
		`0x00400010`:                     {Offset: 0x400010},
		`[[GameAssembly.dll+1A]+30]+2C4`: {Module: "GameAssembly.dll", Offset: 0x1a, Pointers: []int64{0x30, 0x2c4}},
		`["engine.dll"+8]-10`:            {Module: "engine.dll", Offset: 8, Pointers: []int64{-0x10}},
		`[[game.exe+8]]+4`:               {Module: "game.exe", Offset: 8, Pointers: []int64{0, 4}},
		`UnityPlayer.dll`:                {Module: "UnityPlayer.dll"},
	} {
		if parsed, err := ParseAddress(text); err != nil || !reflect.DeepEqual(parsed, expected) {
			t.Errorf("%s became %+v, %v", text, parsed, err)
		}
	}

	for _, text := range []string{"", "player", "pPlayer+10", "THREADSTACK0-00000ABC", "[game.exe+1", "game.exe+1]+2", "game.exe+zz", "game.exe*4", "-5"} {
		if parsed, err := ParseAddress(text); err == nil {
			t.Errorf("%q was accepted as %+v", text, parsed)
		}
	}
}

func TestParseProgramAddress(t *testing.T) {
	for text, expected := range map[string]Address{
		"hollow_knight+1A":     {Module: "hollow_knight", Offset: 0x1a},
		"[[Hollow_Knight+8]]":  {Module: "hollow_knight", Offset: 8, Pointers: []int64{0, 0}},
		"libengine.so+4":       {Module: "libengine.so", Offset: 4},
		`"hollow_knight" + 2C`: {Module: "hollow_knight", Offset: 0x2c},
		"1F4A2C80":             {Offset: 0x1f4a2c80},
	} {
		if parsed, err := ParseProgramAddress(text, "hollow_knight"); err != nil || !reflect.DeepEqual(parsed, expected) {
			t.Errorf("%s became %+v, %v", text, parsed, err)
		}
	}

	if parsed, err := ParseProgramAddress("pPlayer+10", "hollow_knight"); err == nil {
		t.Errorf("a symbol was accepted as %+v", parsed)
	}
}

const scannedScript = `{ Game: Example }
[ENABLE]
aobscanmodule(DAMAGE,game.exe,29 41 10 5D ?? 04) // should be unique
registersymbol(DAMAGE)
DAMAGE+0:
  db 90 90
  nop
[DISABLE]
DAMAGE:
  db 29 41 10
unregistersymbol(DAMAGE)`

func TestParseScript(t *testing.T) {
	patch, err := ParseScript(scannedScript)
	expected := Patch{
		Address:     Address{Module: "game.exe"},
		Signature:   "29 41 10 5D ?? 04",
		Original:    []byte{0x29, 0x41, 0x10},
		Replacement: []byte{0x90, 0x90, 0x90},
	}
	if err != nil || !reflect.DeepEqual(patch, expected) {
		t.Fatalf("unexpected patch %+v, %v", patch, err)
	}

	patch, err = ParseScript("[ENABLE]\n\"game.exe\"+1234:\nnop 3\n[DISABLE]\n")
	if err != nil || patch.Address.Offset != 0x1234 || len(patch.Replacement) != 3 || patch.Original != nil {
		t.Fatalf("unexpected patch %+v, %v", patch, err)
	}

	for name, text := range map[string]string{
		"injection":     "[ENABLE]\nalloc(newmem,2048)\ngame.exe+1:\njmp newmem\n[DISABLE]",
		"instruction":   "[ENABLE]\ngame.exe+1:\nmov eax,1\n[DISABLE]",
		"two places":    "[ENABLE]\ngame.exe+1:\nnop\ngame.exe+9:\nnop\n[DISABLE]",
		"other restore": "[ENABLE]\ngame.exe+1:\nnop\n[DISABLE]\ngame.exe+2:\ndb 41",
		"size":          "[ENABLE]\ngame.exe+1:\nnop 2\n[DISABLE]\ngame.exe+1:\ndb 41",
		"lua":           "{$lua}\nprint(1)\n[ENABLE]\ngame.exe+1:\nnop",
		"empty":         "[ENABLE]\n[DISABLE]",
	} {
		if patch, err := ParseScript(text); err == nil {
			t.Errorf("%s was accepted as %+v", name, patch)
		}
	}
}

func TestParseTable(t *testing.T) {
	entries, err := ParseTable(strings.NewReader(`<?xml version="1.0" encoding="utf-8"?>
<CheatTable CheatEngineTableVersion="45"><CheatEntries>
<CheatEntry><ID>1</ID><Description>"Player"</Description><GroupHeader>1</GroupHeader><CheatEntries>
<CheatEntry><Description>"Health"</Description><LastState Value="100" RealAddress="1234"/><ShowAsSigned>0</ShowAsSigned><VariableType>4 Bytes</VariableType>
<Address>"game.exe"+2040</Address><Offsets><Offset>2C4</Offset><Offset>30</Offset></Offsets><CheatEntries>
<CheatEntry><Description>"Armor"</Description><LastState Value="12,5"/><VariableType>Float</VariableType><Address>+4</Address></CheatEntry>
</CheatEntries></CheatEntry></CheatEntries></CheatEntry>
<CheatEntry><Description>"No damage"</Description><VariableType>Auto Assembler Script</VariableType><AssemblerScript>` + scannedScript + `</AssemblerScript></CheatEntry>
<CheatEntry><Description>"Name"</Description><VariableType>String</VariableType><Address>game.exe+10</Address></CheatEntry>
<CheatEntry><Description>"Base"</Description><VariableType>4 Bytes</VariableType><Address>pPlayer</Address><CheatEntries>
<CheatEntry><Description>"Child"</Description><VariableType>4 Bytes</VariableType><Address>+8</Address></CheatEntry></CheatEntries></CheatEntry>
</CheatEntries><LuaScript>print(1)</LuaScript></CheatTable>`))
	if err != nil || len(entries) != 6 {
		t.Fatalf("unexpected entries %+v, %v", entries, err)
	}

	health, armor, patch := entries[0], entries[1], entries[2]
	if health.Category != "Player" || health.Type != definition.Uint32 || *health.Value != 100 ||
		!reflect.DeepEqual(health.Address, Address{Module: "game.exe", Offset: 0x2040, Pointers: []int64{0x30, 0x2c4}}) {
		t.Fatalf("unexpected health %+v", health)
	}

	if armor.Problem != nil || *armor.Value != 12.5 || !reflect.DeepEqual(armor.Address.Pointers, []int64{0x30, 0x2c8}) {
		t.Fatalf("unexpected armor %+v", armor)
	}

	if patch.Problem != nil || patch.Patch.Signature == "" || patch.Name != "No damage" {
		t.Fatalf("unexpected patch %+v", patch)
	}

	for _, entry := range entries[3:] {
		if entry.Problem == nil {
			t.Fatalf("%s should have a problem", entry.Name)
		}
	}

	if _, err := ParseTable(strings.NewReader("<html/>")); err == nil {
		t.Fatal("another file was accepted")
	}
}
