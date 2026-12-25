package exchange

import (
	"encoding/json"
	"time"

	"github.com/CheatersUnited/Hexolium/donation"
)

type Catalog struct {
	Packs []Pack `json:"packs"`
}

type Pack struct {
	ID         string          `json:"id"`
	Version    int32           `json:"version"`
	Verified   bool            `json:"verified"`
	UpdatedAt  time.Time       `json:"updatedAt"`
	Notes      string          `json:"notes"`
	Creator    Creator         `json:"creator"`
	Definition json.RawMessage `json:"definition"`
}

type Creator struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Donations []donation.Link `json:"donations"`
}
