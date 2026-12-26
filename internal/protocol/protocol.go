package protocol

import (
	"encoding/json"
	"time"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/discovery"
	"github.com/CheatersUnited/Hexolium/catalyst/engine"
	"github.com/CheatersUnited/Hexolium/catalyst/search"
)

type Method string

const (
	Attach      Method = "attach"
	Status      Method = "status"
	Refresh     Method = "refresh"
	Enable      Method = "enable"
	Disable     Method = "disable"
	StartSearch Method = "startSearch"
	NextSearch  Method = "nextSearch"
	UndoSearch  Method = "undoSearch"
	ListMatches Method = "listMatches"
	WatchWrites Method = "watchWrites"
	ReadMemory  Method = "readMemory"
	WriteValue  Method = "writeValue"
	ReadValues  Method = "readValues"
	FindPaths   Method = "findPaths"
	FindWriters Method = "findWriters"
	LocateValue Method = "locateValue"
	LocateCode  Method = "locateCode"
	Load        Method = "load"
)

type Request struct {
	ID         uint64          `json:"id"`
	Method     Method          `json:"method"`
	Parameters json.RawMessage `json:"parameters,omitempty"`
}

type Response struct {
	ID     uint64          `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

type AttachParameters struct {
	Definition definition.Definition `json:"definition"`
}

type AttachResult struct {
	Hash     string         `json:"sha256"`
	Started  time.Time      `json:"started"`
	Verified bool           `json:"verified"`
	Build    string         `json:"build,omitempty"`
	Cheats   []engine.State `json:"cheats"`
}

type CheatParameters struct {
	ID    string   `json:"id"`
	Value *float64 `json:"value,omitempty"`
}

type SearchParameters struct {
	Type      definition.ValueType `json:"type,omitempty"`
	Condition search.Condition     `json:"condition"`
}

type MatchesParameters struct {
	Limit int `json:"limit"`
}

type SearchResult struct {
	Count    int            `json:"count"`
	Matches  []search.Match `json:"matches"`
	Undoable bool           `json:"undoable"`
}

type WatchParameters struct {
	Address uint64 `json:"address"`
	Size    int    `json:"size"`
	Seconds int    `json:"seconds"`
}

type ReadParameters struct {
	Address uint64 `json:"address"`
	Size    int    `json:"size"`
}

type ValuesParameters struct {
	Addresses []uint64             `json:"addresses"`
	Type      definition.ValueType `json:"type"`
}

type PathParameters struct {
	Address uint64               `json:"address"`
	Type    definition.ValueType `json:"type"`
}

type LocateValueParameters struct {
	Place discovery.Place      `json:"place"`
	Type  definition.ValueType `json:"type"`
}

type LocateCodeParameters struct {
	Place discovery.Place `json:"place"`
	Size  int             `json:"size"`
}

type LoadParameters struct {
	Cheats []definition.Cheat `json:"cheats"`
}

type WriteParameters struct {
	Address uint64               `json:"address"`
	Type    definition.ValueType `json:"type"`
	Value   float64              `json:"value"`
}
