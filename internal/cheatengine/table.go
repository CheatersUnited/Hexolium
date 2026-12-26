package cheatengine

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
)

type Entry struct {
	Name     string
	Category string
	Address  Address
	Type     definition.ValueType
	Value    *float64
	Patch    *Patch
	Problem  error
}

type table struct {
	XMLName xml.Name     `xml:"CheatTable"`
	Entries []tableEntry `xml:"CheatEntries>CheatEntry"`
}

type tableEntry struct {
	Description string `xml:"Description"`
	LastState   struct {
		Value string `xml:"Value,attr"`
	} `xml:"LastState"`
	GroupHeader  string       `xml:"GroupHeader"`
	VariableType string       `xml:"VariableType"`
	Signed       string       `xml:"ShowAsSigned"`
	Hexadecimal  string       `xml:"ShowAsHex"`
	Address      string       `xml:"Address"`
	Offsets      []string     `xml:"Offsets>Offset"`
	Script       string       `xml:"AssemblerScript"`
	Entries      []tableEntry `xml:"CheatEntries>CheatEntry"`
}

const (
	maximumLabelLength = 100
	scriptType         = "Auto Assembler Script"
)

var (
	errNoTable    = errors.New("this file is not a Cheat Engine table")
	errParent     = errors.New("the address depends on an entry that cannot be taken over")
	variableTypes = map[string][2]definition.ValueType{
		"Byte":    {definition.Int8, definition.Uint8},
		"2 Bytes": {definition.Int16, definition.Uint16},
		"4 Bytes": {definition.Int32, definition.Uint32},
		"8 Bytes": {definition.Int64, definition.Uint64},
		"Float":   {definition.Float32, definition.Float32},
		"Double":  {definition.Float64, definition.Float64},
	}
)

func ParseTable(content io.Reader) ([]Entry, error) {
	var parsed table
	decoder := xml.NewDecoder(content)
	decoder.CharsetReader = readLatin
	if err := decoder.Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%w: %w", errNoTable, err)
	}

	return convertEntries(parsed.Entries, "", nil), nil
}

func convertEntries(entries []tableEntry, category string, parent *Address) []Entry {
	converted := []Entry{}
	for _, entry := range entries {
		name := shorten(strings.Trim(strings.TrimSpace(entry.Description), `"`))
		address, addressProblem := entry.address(parent)
		nestedParent := &address
		if addressProblem != nil {
			nestedParent = nil
		}

		nestedCategory := category
		if entry.isHeader() {
			nestedCategory = name
		} else {
			created := Entry{Name: name, Category: category}
			if entry.VariableType == scriptType {
				patch, err := ParseScript(entry.Script)
				created.Patch, created.Problem = &patch, err
			} else {
				created.Address, created.Problem = address, addressProblem
				created.readValue(entry)
			}

			if created.Name == "" {
				created.Name = "Unnamed cheat"
			}

			converted = append(converted, created)
		}

		converted = append(converted, convertEntries(entry.Entries, nestedCategory, nestedParent)...)
	}

	return converted
}

func (created *Entry) readValue(entry tableEntry) {
	types, ok := variableTypes[entry.VariableType]
	if !ok {
		created.Problem = fmt.Errorf("Hexolium does not support values of the kind %q", entry.VariableType)
		return
	}

	created.Type = types[0]
	if entry.Signed == "0" || (entry.Signed == "" && created.Type == definition.Int8) {
		created.Type = types[1]
	}

	base := 10
	if entry.Hexadecimal == "1" {
		base = 16
	}

	if created.Type == definition.Float32 || created.Type == definition.Float64 {
		number, err := strconv.ParseFloat(strings.Replace(entry.LastState.Value, ",", ".", 1), 64)
		if err == nil && !math.IsNaN(number) && !math.IsInf(number, 0) {
			created.Value = &number
		}

		return
	}

	if whole, err := strconv.ParseInt(entry.LastState.Value, base, 64); err == nil {
		number := float64(whole)
		created.Value = &number
	}
}

func (entry tableEntry) isHeader() bool {
	return entry.GroupHeader == "1" || (entry.Address == "" && entry.Script == "")
}

func (entry tableEntry) address(parent *Address) (Address, error) {
	text := strings.TrimSpace(entry.Address)
	var parsed Address
	if strings.HasPrefix(text, "+") || strings.HasPrefix(text, "-") {
		if parent == nil {
			return Address{}, errParent
		}

		offset, err := ParseOffset(text)
		if err != nil {
			return Address{}, err
		}

		parsed = parent.add(offset)
	} else {
		var err error
		if parsed, err = ParseAddress(text); err != nil {
			return Address{}, err
		}
	}

	parsed.Pointers = append([]int64{}, parsed.Pointers...)
	for index := len(entry.Offsets) - 1; index >= 0; index-- {
		offset, err := ParseOffset(entry.Offsets[index])
		if err != nil {
			return Address{}, err
		}

		parsed.Pointers = append(parsed.Pointers, offset)
	}

	return parsed, nil
}

func shorten(text string) string {
	if characters := []rune(text); len(characters) > maximumLabelLength {
		return string(characters[:maximumLabelLength])
	}

	return text
}

func readLatin(_ string, input io.Reader) (io.Reader, error) {
	content, err := io.ReadAll(input)
	characters := make([]rune, len(content))
	for index, value := range content {
		characters[index] = rune(value)
	}

	return strings.NewReader(string(characters)), err
}
