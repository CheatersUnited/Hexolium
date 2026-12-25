package protocol

import (
	"encoding/json"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/engine"
)

type Method string

const (
	Attach  Method = "attach"
	Status  Method = "status"
	Refresh Method = "refresh"
	Enable  Method = "enable"
	Disable Method = "disable"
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
	Verified bool           `json:"verified"`
	Build    string         `json:"build,omitempty"`
	Cheats   []engine.State `json:"cheats"`
}

type CheatParameters struct {
	ID    string   `json:"id"`
	Value *float64 `json:"value,omitempty"`
}
