package assistant

import (
	"context"
	"errors"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/search"
	"github.com/CheatersUnited/Hexolium/internal/workshop"
)

const instructions = `Hexolium creates cheats for singleplayer games. These tools control its editor while the user plays.

1. Call status. If no game is open, call list_games and open_game, and ask the user to start the game.
2. Ask the user for a number the game shows, then call start_search. Ask them to change it in the game and call narrow_search with the new number until only a few matches are left. Use undo_search after a wrong step. For bars without a number, start with the comparison unknown and the type float32 and narrow with increased and decreased.
3. Test a match with write_value and ask the user whether the game shows the new number.
4. Call create_value_cheat, or call find_writers while the user changes the value in the game and pass a result to create_code_cheat. Replacing an instruction with 90 bytes switches it off.
5. A cheat with the check "later" needs a restart of the game. Afterwards it has the check "now": ask for the number the game shows and call confirm_value.

Addresses change with every start of the game. Publishing and deleting are only possible for the user inside Hexolium.`

type none struct{}

type openInput struct {
	Name       string `json:"name" jsonschema:"name of the game"`
	Executable string `json:"executable,omitempty" jsonschema:"file name of the running program, such as game.exe"`
	SteamAppID uint32 `json:"steamAppId,omitempty" jsonschema:"Steam app id, 0 if unknown"`
}

type searchInput struct {
	Type       definition.ValueType `json:"type,omitempty" jsonschema:"int8, uint8, int16, uint16, int32, uint32, int64, uint64, float32 or float64. Leave it empty to try the common types"`
	Comparison search.Comparison    `json:"comparison" jsonschema:"exact, between or unknown"`
	Value      float64              `json:"value,omitempty" jsonschema:"the number, or the lower limit for between"`
	Maximum    float64              `json:"maximum,omitempty" jsonschema:"the upper limit for between"`
}

type narrowInput struct {
	Comparison search.Comparison `json:"comparison" jsonschema:"exact, between, changed, unchanged, increased or decreased"`
	Value      float64           `json:"value,omitempty" jsonschema:"the number, or the lower limit for between"`
	Maximum    float64           `json:"maximum,omitempty" jsonschema:"the upper limit for between"`
}

type matchInput struct {
	Address uint64               `json:"address" jsonschema:"address of the match"`
	Type    definition.ValueType `json:"type" jsonschema:"type of the match"`
}

type matchesInput struct {
	Matches []matchInput `json:"matches"`
}

type writeInput struct {
	matchInput
	Value float64 `json:"value" jsonschema:"the number to write"`
}

type description struct {
	Name        string `json:"name" jsonschema:"short English name, such as Infinite health"`
	Description string `json:"description,omitempty" jsonschema:"one English sentence that says what the cheat does"`
	Category    string `json:"category,omitempty" jsonschema:"group of the cheat, such as Player"`
}

type behavior struct {
	Mode    definition.Mode `json:"mode" jsonschema:"freeze holds the number, atLeast and atMost only limit it, set writes it once, add adds it once"`
	Number  float64         `json:"number" jsonschema:"suggested number"`
	Minimum *float64        `json:"minimum,omitempty" jsonschema:"smallest number a player may choose"`
	Maximum *float64        `json:"maximum,omitempty" jsonschema:"largest number a player may choose"`
}

type valueCheatInput struct {
	matchInput
	description
	behavior
}

type addressCheatInput struct {
	Address string               `json:"address" jsonschema:"address as in Cheat Engine, such as game.exe+1A2B3C"`
	Offsets string               `json:"offsets,omitempty" jsonschema:"hexadecimal pointer offsets in the order in which they are followed, separated by commas"`
	Type    definition.ValueType `json:"type" jsonschema:"type of the value"`
	description
	behavior
}

type codeCheatInput struct {
	description
	Module      string `json:"module,omitempty" jsonschema:"module of the instruction, empty for the game itself"`
	Signature   string `json:"signature,omitempty" jsonschema:"unique bytes around the instruction, ?? stands for any byte"`
	Hash        string `json:"hash,omitempty" jsonschema:"hash of the file if find_writers returned one instead of a signature"`
	Offset      int64  `json:"offset" jsonschema:"distance from the signature to the changed bytes"`
	Original    string `json:"original" jsonschema:"bytes that are there now"`
	Replacement string `json:"replacement" jsonschema:"new bytes with the same length"`
}

type identifierInput struct {
	ID string `json:"id" jsonschema:"id of the cheat"`
}

type activeInput struct {
	ID     string   `json:"id" jsonschema:"id of the cheat"`
	Active bool     `json:"active"`
	Number *float64 `json:"number,omitempty" jsonschema:"number to use instead of the suggested one"`
}

type confirmInput struct {
	ID    string  `json:"id" jsonschema:"id of the cheat"`
	Shown float64 `json:"shown" jsonschema:"the number the game shows now"`
}

type combineInput struct {
	ID      string `json:"id" jsonschema:"id of the cheat that remains"`
	AddedID string `json:"addedId" jsonschema:"id of the cheat that becomes part of it"`
}

type editInput struct {
	ID          string           `json:"id" jsonschema:"id of the cheat"`
	Name        *string          `json:"name,omitempty"`
	Description *string          `json:"description,omitempty"`
	Category    *string          `json:"category,omitempty"`
	Mode        *definition.Mode `json:"mode,omitempty" jsonschema:"freeze, atLeast, atMost, set or add"`
	Number      *float64         `json:"number,omitempty" jsonschema:"suggested number"`
	Minimum     *float64         `json:"minimum,omitempty" jsonschema:"smallest number a player may choose"`
	Maximum     *float64         `json:"maximum,omitempty" jsonschema:"largest number a player may choose"`
}

func newServer(editor *workshop.Workshop, version string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "hexolium", Title: "Hexolium", Version: version}, &mcp.ServerOptions{Instructions: instructions})
	add(server, "status", "Show the open game, the connection and all cheats of the user for it", func(none) (any, error) {
		return editor.State(), nil
	})
	add(server, "list_games", "List running programs from Steam and the games the user has made cheats for", func(none) (any, error) {
		return map[string]any{"running": editor.RunningPrograms(), "drafts": editor.Drafts()}, nil
	})
	add(server, "open_game", "Open a game in the editor. Hexolium connects once the game runs", func(input openInput) (any, error) {
		err := editor.Open(input.Name, input.SteamAppID, input.Executable)
		return editor.State(), err
	})
	add(server, "start_search", "Search the memory of the game for a number", func(input searchInput) (any, error) {
		return editor.StartSearch(input.Type, input.Comparison, input.Value, input.Maximum)
	})
	add(server, "narrow_search", "Keep only the matches that fit the current state of the game", func(input narrowInput) (any, error) {
		return editor.NextSearch(input.Comparison, input.Value, input.Maximum)
	})
	add(server, "undo_search", "Return to the matches before the last narrow_search", func(none) (any, error) {
		return editor.UndoSearch()
	})
	add(server, "read_values", "Read the current numbers of matches", func(input matchesInput) (any, error) {
		matches := make([]search.Match, 0, len(input.Matches))
		for _, match := range input.Matches {
			matches = append(matches, match.match())
		}

		return editor.ReadMatches(matches)
	})
	add(server, "write_value", "Write a number into the running game once", func(input writeInput) (any, error) {
		return "written", editor.WriteMatch(input.match(), input.Value)
	})
	add(server, "find_writers", "Watch a match for ten seconds and list the instructions that change it. The user has to change the value in the game during that time",
		func(input matchInput) (any, error) { return editor.FindWriters(input.match()) })
	add(server, "create_value_cheat", "Create a cheat from a match. Hexolium looks for a way to it that survives a restart", func(input valueCheatInput) (any, error) {
		entry, err := editor.FindPaths(input.match())
		if err != nil {
			return nil, err
		}

		if entry == nil {
			return nil, errors.New("no lasting way leads to this value. Try find_writers or another match")
		}

		return save(editor, *entry, input.description, &input.behavior)
	})
	add(server, "create_address_cheat", "Create a cheat from an address or pointer that is known from Cheat Engine", func(input addressCheatInput) (any, error) {
		entry, err := editor.LocateAddress(input.Address, input.Offsets, input.Type)
		if err != nil {
			return nil, err
		}

		return save(editor, *entry, input.description, &input.behavior)
	})
	add(server, "create_code_cheat", "Create a cheat that replaces the bytes of an instruction while it is switched on", func(input codeCheatInput) (any, error) {
		entry := workshop.Entry{
			Kind:        workshop.PatchKind,
			Module:      input.Module,
			Signature:   input.Signature,
			Hash:        input.Hash,
			Offset:      input.Offset,
			Original:    input.Original,
			Replacement: input.Replacement,
		}
		return save(editor, entry, input.description, nil)
	})
	add(server, "edit_cheat", "Change the description or behavior of a cheat", func(input editInput) (any, error) {
		return edit(editor, input)
	})
	add(server, "set_cheat_active", "Switch a cheat on or off in the running game", func(input activeInput) (any, error) {
		err := editor.SetActive(input.ID, input.Active, input.Number)
		return editor.State().Cheats, err
	})
	add(server, "confirm_value", "Check a cheat after a restart of the game and drop every way that leads somewhere else", func(input confirmInput) (any, error) {
		err := editor.ConfirmValue(input.ID, input.Shown)
		return editor.State().Cheats, err
	})
	add(server, "combine_cheats", "Join two checked cheats into one switch", func(input combineInput) (any, error) {
		err := editor.CombineCheats(input.ID, input.AddedID)
		return editor.State().Cheats, err
	})
	add(server, "separate_cheat", "Split a combined cheat into single cheats", func(input identifierInput) (any, error) {
		err := editor.SeparateCheat(input.ID)
		return editor.State().Cheats, err
	})
	return server
}

func (input matchInput) match() search.Match {
	return search.Match{Address: input.Address, Type: input.Type}
}

func add[Input any](server *mcp.Server, name, description string, action func(Input) (any, error)) {
	mcp.AddTool(server, &mcp.Tool{Name: name, Description: description}, func(_ context.Context, _ *mcp.CallToolRequest, input Input) (*mcp.CallToolResult, any, error) {
		result, err := action(input)
		return nil, result, err
	})
}

func save(editor *workshop.Workshop, entry workshop.Entry, described description, behaved *behavior) (any, error) {
	entry.Name = described.Name
	entry.Description = described.Description
	entry.Category = described.Category
	if behaved != nil {
		entry.Mode = behaved.Mode
		entry.Default = behaved.Number
		entry.Minimum = behaved.Minimum
		entry.Maximum = behaved.Maximum
	}

	id, err := editor.SaveCheat(entry)
	if err != nil {
		return nil, err
	}

	return find(editor, id)
}

func edit(editor *workshop.Workshop, input editInput) (any, error) {
	cheat, err := find(editor, input.ID)
	if err != nil {
		return nil, err
	}

	entry := cheat.Entry
	replace(&entry.Name, input.Name)
	replace(&entry.Description, input.Description)
	replace(&entry.Category, input.Category)
	replace(&entry.Mode, input.Mode)
	replace(&entry.Default, input.Number)
	if input.Minimum != nil {
		entry.Minimum = input.Minimum
	}

	if input.Maximum != nil {
		entry.Maximum = input.Maximum
	}

	if _, err := editor.SaveCheat(entry); err != nil {
		return nil, err
	}

	return find(editor, input.ID)
}

func replace[Value any](target, value *Value) {
	if value != nil {
		*target = *value
	}
}

func find(editor *workshop.Workshop, id string) (workshop.Cheat, error) {
	cheats := editor.State().Cheats
	index := slices.IndexFunc(cheats, func(cheat workshop.Cheat) bool { return cheat.Entry.ID == id })
	if index < 0 {
		return workshop.Cheat{}, errors.New("this cheat does not exist")
	}

	return cheats[index], nil
}
