package definition

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/CheatersUnited/Hexolium/catalyst/signature"
)

const (
	FormatVersion            = 1
	maximumAdditionalEffects = 15
)

type Resolution string

const (
	Direct   Resolution = "direct"
	Absolute Resolution = "absolute"
	Relative Resolution = "relative"
)

type Mode string

const (
	Set     Mode = "set"
	Add     Mode = "add"
	Freeze  Mode = "freeze"
	AtLeast Mode = "atLeast"
	AtMost  Mode = "atMost"
)

type Definition struct {
	FormatVersion int     `json:"formatVersion"`
	Game          Game    `json:"game"`
	Builds        []Build `json:"builds,omitempty"`
	Cheats        []Cheat `json:"cheats"`
}

type Game struct {
	Name       string `json:"name"`
	Executable string `json:"executable"`
	SteamAppID uint32 `json:"steamAppId,omitempty"`
}

type Build struct {
	Hash  string `json:"sha256"`
	Label string `json:"label"`
}

type Cheat struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Category    string   `json:"category,omitempty"`
	Value       *Value   `json:"value,omitempty"`
	Patch       *Patch   `json:"patch,omitempty"`
	Additional  []Effect `json:"additional,omitempty"`
}

type Effect struct {
	Name  string `json:"name,omitempty"`
	Value *Value `json:"value,omitempty"`
	Patch *Patch `json:"patch,omitempty"`
}

type Location struct {
	Module    string `json:"module,omitempty"`
	Signature string `json:"signature,omitempty"`
	Hash      string `json:"sha256,omitempty"`
	Offset    int64  `json:"offset,omitempty"`
}

type Value struct {
	Location      Location   `json:"location"`
	Resolution    Resolution `json:"resolution"`
	TrailingBytes int64      `json:"trailingBytes,omitempty"`
	Pointers      []int64    `json:"pointers,omitempty"`
	Type          ValueType  `json:"type"`
	Mode          Mode       `json:"mode"`
	Default       float64    `json:"default"`
	Minimum       *float64   `json:"minimum,omitempty"`
	Maximum       *float64   `json:"maximum,omitempty"`
}

type Patch struct {
	Location    Location `json:"location"`
	Original    Bytes    `json:"original"`
	Replacement Bytes    `json:"replacement"`
}

type Bytes []byte

func (value Bytes) MarshalJSON() ([]byte, error) {
	return json.Marshal(strings.ToUpper(fmt.Sprintf("% x", []byte(value))))
}

func (value *Bytes) UnmarshalJSON(content []byte) error {
	var text string
	if err := json.Unmarshal(content, &text); err != nil {
		return err
	}

	decoded, err := hex.DecodeString(strings.Join(strings.Fields(text), ""))
	if err != nil {
		return fmt.Errorf("invalid byte list: %w", err)
	}

	*value = decoded
	return nil
}

var (
	identifierPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	hashPattern       = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func Parse(content []byte) (Definition, error) {
	var parsed Definition
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&parsed); err != nil {
		return Definition{}, fmt.Errorf("read cheat definition: %w", err)
	}

	if _, err := decoder.Token(); err != io.EOF {
		return Definition{}, errors.New("read cheat definition: unexpected content after the definition")
	}

	return parsed, parsed.Validate()
}

func (definition Definition) Validate() error {
	if definition.FormatVersion != FormatVersion {
		return fmt.Errorf("unsupported format version %d", definition.FormatVersion)
	}

	if definition.Game.Name == "" {
		return errors.New("game name is missing")
	}

	if definition.Game.Executable == "" || strings.ContainsAny(definition.Game.Executable, `/\`) {
		return errors.New("game executable must be a file name without a path")
	}

	for _, build := range definition.Builds {
		if !hashPattern.MatchString(build.Hash) {
			return fmt.Errorf("build %q has an invalid SHA-256 hash", build.Label)
		}
	}

	return ValidateCheats(definition.Cheats)
}

func ValidateCheats(cheats []Cheat) error {
	identifiers := map[string]bool{}
	for _, cheat := range cheats {
		if identifiers[cheat.ID] {
			return fmt.Errorf("cheat id %q is used more than once", cheat.ID)
		}

		identifiers[cheat.ID] = true
		if err := cheat.validate(); err != nil {
			return fmt.Errorf("cheat %q: %w", cheat.ID, err)
		}
	}

	return nil
}

func IsLinuxProgram(executable string) bool {
	return !strings.HasSuffix(strings.ToLower(executable), ".exe")
}

func (definition Definition) FindBuild(hash string) (Build, bool) {
	for _, build := range definition.Builds {
		if build.Hash == hash {
			return build, true
		}
	}

	return Build{}, false
}

func (cheat Cheat) Effects() []Effect {
	return append([]Effect{{Name: cheat.Name, Value: cheat.Value, Patch: cheat.Patch}}, cheat.Additional...)
}

func (cheat Cheat) Momentary() bool {
	return cheat.Value != nil && cheat.Value.Mode.Momentary()
}

func (mode Mode) Momentary() bool {
	return mode == Set || mode == Add
}

func (effect Effect) Location() Location {
	if effect.Value != nil {
		return effect.Value.Location
	}

	return effect.Patch.Location
}

func (cheat Cheat) validate() error {
	if !identifierPattern.MatchString(cheat.ID) {
		return errors.New("id may only contain lowercase letters, digits and single hyphens")
	}

	if cheat.Name == "" {
		return errors.New("name is missing")
	}

	if len(cheat.Additional) > maximumAdditionalEffects {
		return fmt.Errorf("a cheat can change at most %d places", maximumAdditionalEffects+1)
	}

	for index, effect := range cheat.Effects() {
		if err := effect.validate(); err != nil {
			if index > 0 {
				return fmt.Errorf("additional place %d: %w", index, err)
			}

			return err
		}

		if effect.momentary() != cheat.Momentary() {
			return errors.New("a cheat cannot mix changes that happen once with changes that last")
		}
	}

	return nil
}

func (effect Effect) momentary() bool {
	return effect.Value != nil && effect.Value.Mode.Momentary()
}

func (effect Effect) validate() error {
	if (effect.Value == nil) == (effect.Patch == nil) {
		return errors.New("exactly one of value and patch is required")
	}

	if err := effect.Location().validate(); err != nil {
		return err
	}

	if effect.Value != nil {
		return effect.Value.validate()
	}

	return effect.Patch.validate()
}

func (location Location) Fixed() bool {
	return location.Hash != ""
}

func (location Location) validate() error {
	if !location.Fixed() {
		_, err := signature.Parse(location.Signature)
		return err
	}

	if location.Signature != "" {
		return errors.New("a location needs either a signature or the hash of its file")
	}

	if !hashPattern.MatchString(location.Hash) {
		return errors.New("the location has an invalid SHA-256 hash")
	}

	if location.Offset < 0 {
		return errors.New("a fixed location needs a positive offset")
	}

	return nil
}

func (value Value) validate() error {
	switch value.Resolution {
	case Direct, Absolute, Relative:
	default:
		return fmt.Errorf("unknown resolution %q", value.Resolution)
	}

	if value.TrailingBytes != 0 && value.Resolution != Relative {
		return errors.New("trailing bytes require the relative resolution")
	}

	switch value.Mode {
	case Set, Add, Freeze, AtLeast, AtMost:
	default:
		return fmt.Errorf("unknown mode %q", value.Mode)
	}

	if value.Minimum != nil && value.Maximum != nil && *value.Minimum > *value.Maximum {
		return errors.New("minimum is greater than maximum")
	}

	_, err := value.Encode(value.Default)
	return err
}

func (patch Patch) validate() error {
	if len(patch.Original) == 0 || len(patch.Original) != len(patch.Replacement) {
		return errors.New("original and replacement need the same length and at least one byte")
	}

	if bytes.Equal(patch.Original, patch.Replacement) {
		return errors.New("replacement does not change anything")
	}

	return nil
}
