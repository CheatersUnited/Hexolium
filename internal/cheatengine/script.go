package cheatengine

import (
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type Patch struct {
	Address     Address
	Signature   string
	Original    []byte
	Replacement []byte
}

type script struct {
	scans   map[string]scan
	target  string
	address Address
	bytes   []byte
}

type scan struct {
	module    string
	signature string
}

const maximumPatchSize = 256

var (
	blockComments = regexp.MustCompile(`(?s)\{.*?\}|/\*.*?\*/`)
	scanPattern   = regexp.MustCompile(`(?i)^aobscan(module)?\s*\(([^)]*)\)$`)
	symbolPattern = regexp.MustCompile(`(?i)^(un)?registersymbol\s*\([^)]*\)$`)
	labelPattern  = regexp.MustCompile(`^([A-Za-z_]\w*)\s*((?:[+-].*)?)$`)
	emptyPattern  = regexp.MustCompile(`(?i)^nop(?:\s+([0-9a-f]+))?$`)

	errOwnCode = errors.New("the script brings its own code, but Hexolium only takes over scripts that replace bytes")
	errPlaces  = errors.New("the script changes more than one place")
	errNoBytes = errors.New("the script does not replace any bytes")
)

func ParseScript(text string) (Patch, error) {
	if strings.Contains(strings.ToLower(text), "{$lua}") {
		return Patch{}, errOwnCode
	}

	enable, disable := splitScript(blockComments.ReplaceAllString(text, ""))
	enabled := script{scans: map[string]scan{}}
	if err := enabled.read(enable); err != nil {
		return Patch{}, err
	}

	if len(enabled.bytes) == 0 {
		return Patch{}, errNoBytes
	}

	disabled := script{scans: enabled.scans}
	if err := disabled.read(disable); err != nil {
		return Patch{}, err
	}

	if len(disabled.bytes) > 0 && !disabled.sameTarget(enabled) {
		return Patch{}, errPlaces
	}

	size := max(len(enabled.bytes), len(disabled.bytes))
	if size > maximumPatchSize {
		return Patch{}, fmt.Errorf("the script replaces more than %d bytes", maximumPatchSize)
	}

	if len(disabled.bytes) > 0 && len(disabled.bytes) != len(enabled.bytes) {
		return Patch{}, errors.New("the script replaces and restores a different number of bytes")
	}

	created := Patch{Address: enabled.address, Original: disabled.bytes, Replacement: enabled.bytes}
	if found, ok := enabled.scans[strings.ToLower(enabled.target)]; ok {
		created.Signature = found.signature
		created.Address.Module = found.module
	}

	return created, nil
}

func splitScript(text string) (string, string) {
	lower := strings.ToLower(text)
	start, end := strings.Index(lower, "[enable]"), strings.Index(lower, "[disable]")
	if start < 0 {
		return text, ""
	}

	if end < start {
		return text[start+len("[enable]"):], ""
	}

	return text[:start] + "\n" + text[start+len("[enable]"):end], text[end+len("[disable]"):]
}

func (script *script) read(text string) error {
	placed := false
	for line := range strings.Lines(text) {
		line, _, _ = strings.Cut(line, "//")
		line = strings.TrimSpace(line)
		switch {
		case line == "" || symbolPattern.MatchString(line):
		case scanPattern.MatchString(line):
			if err := script.addScan(scanPattern.FindStringSubmatch(line)); err != nil {
				return err
			}
		case strings.HasSuffix(line, ":"):
			if placed {
				return errPlaces
			}

			placed = true
			if err := script.place(strings.TrimSpace(strings.TrimSuffix(line, ":"))); err != nil {
				return err
			}
		default:
			content, err := assemble(line)
			if err != nil || !placed {
				return errOwnCode
			}

			script.bytes = append(script.bytes, content...)
		}
	}

	return nil
}

func (script *script) addScan(match []string) error {
	arguments := strings.Split(match[2], ",")
	found := scan{}
	if match[1] != "" && len(arguments) == 3 {
		found.module = strings.Trim(strings.TrimSpace(arguments[1]), `"`)
	} else if match[1] != "" || len(arguments) != 2 {
		return errors.New("the script contains a search Hexolium does not understand")
	}

	found.signature = normalizePattern(arguments[len(arguments)-1])
	script.scans[strings.ToLower(strings.TrimSpace(arguments[0]))] = found
	return nil
}

func (script *script) place(text string) error {
	if match := labelPattern.FindStringSubmatch(text); match != nil {
		if _, ok := script.scans[strings.ToLower(match[1])]; ok {
			offset, err := parseSum(match[2])
			if err != nil {
				return err
			}

			script.target = match[1]
			script.address = Address{Offset: uint64(offset)}
			return nil
		}
	}

	parsed, err := ParseAddress(text)
	if err != nil {
		return err
	}

	if len(parsed.Pointers) > 0 {
		return errOwnCode
	}

	script.address = parsed
	return nil
}

func (script script) sameTarget(other script) bool {
	return strings.EqualFold(script.target, other.target) && script.address.Offset == other.address.Offset &&
		strings.EqualFold(script.address.Module, other.address.Module)
}

func assemble(line string) ([]byte, error) {
	if match := emptyPattern.FindStringSubmatch(line); match != nil {
		count := int64(1)
		if match[1] != "" {
			var err error
			if count, err = strconv.ParseInt(match[1], 16, 64); err != nil || count > maximumPatchSize {
				return nil, errOwnCode
			}
		}

		return []byte(strings.Repeat("\x90", int(count))), nil
	}

	name, list, found := strings.Cut(line, " ")
	if !found || !strings.EqualFold(name, "db") {
		return nil, errOwnCode
	}

	var content []byte
	for _, field := range strings.FieldsFunc(list, func(character rune) bool { return character == ' ' || character == ',' || character == '\t' }) {
		if len(field) == 1 {
			field = "0" + field
		}

		decoded, err := hex.DecodeString(field)
		if err != nil {
			return nil, errOwnCode
		}

		content = append(content, decoded...)
	}

	return content, nil
}

func normalizePattern(text string) string {
	var fields []string
	for _, field := range strings.Fields(strings.ToUpper(text)) {
		for len(field) > 2 && len(field)%2 == 0 {
			fields = append(fields, normalizeByte(field[:2]))
			field = field[2:]
		}

		fields = append(fields, normalizeByte(field))
	}

	return strings.Join(fields, " ")
}

func normalizeByte(field string) string {
	if strings.ContainsAny(field, "?*X") {
		return "??"
	}

	return field
}
