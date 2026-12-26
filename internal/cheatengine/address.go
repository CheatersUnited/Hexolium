package cheatengine

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type Address struct {
	Module   string
	Offset   uint64
	Pointers []int64
}

var (
	quotedPattern = regexp.MustCompile(`^"([^"]+)"(.*)$`)
	modulePattern = regexp.MustCompile(`^(.*\.[A-Za-z][A-Za-z0-9]*)\s*((?:[+-].*)?)$`)
	offsetPattern = regexp.MustCompile(`^\s*([+-])\s*([^+\-\s]+)\s*`)

	errEmptyAddress = errors.New("enter an address")
	errBrackets     = errors.New("the brackets of the address do not match")
)

func ParseAddress(text string) (Address, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Address{}, errEmptyAddress
	}

	depth := 0
	for strings.HasPrefix(text, "[") {
		depth++
		text = strings.TrimSpace(text[1:])
	}

	parts := strings.Split(text, "]")
	if len(parts) != depth+1 {
		return Address{}, errBrackets
	}

	parsed, err := parseBase(strings.TrimSpace(parts[0]))
	if err != nil {
		return Address{}, err
	}

	for _, part := range parts[1:] {
		offset, err := parseSum(part)
		if err != nil {
			return Address{}, err
		}

		parsed.Pointers = append(parsed.Pointers, offset)
	}

	return parsed, nil
}

func ParseProgramAddress(text, program string) (Address, error) {
	start := strings.TrimLeft(text, "[ ")
	if program != "" && len(start) >= len(program) && strings.EqualFold(start[:len(program)], program) {
		text = strings.TrimSuffix(text, start) + `"` + program + `"` + start[len(program):]
	}

	return ParseAddress(text)
}

func ParseOffset(text string) (int64, error) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "+") && !strings.HasPrefix(text, "-") {
		text = "+" + text
	}

	return parseSum(text)
}

func (address Address) add(offset int64) Address {
	if last := len(address.Pointers) - 1; last >= 0 {
		address.Pointers = append([]int64{}, address.Pointers...)
		address.Pointers[last] += offset
		return address
	}

	address.Offset += uint64(offset)
	return address
}

func parseBase(text string) (Address, error) {
	if strings.Contains(text, "[") {
		return Address{}, errBrackets
	}

	var parsed Address
	rest := text
	if match := quotedPattern.FindStringSubmatch(text); match != nil {
		parsed.Module, rest = match[1], match[2]
	} else if match := modulePattern.FindStringSubmatch(text); match != nil {
		parsed.Module, rest = strings.TrimSpace(match[1]), match[2]
	} else {
		rest = "+" + text
	}

	if strings.ContainsAny(parsed.Module, `/\`) {
		return Address{}, fmt.Errorf("%q is not the name of a module", parsed.Module)
	}

	offset, err := parseSum(rest)
	if err != nil {
		return Address{}, err
	}

	if offset < 0 {
		return Address{}, fmt.Errorf("the address %q is negative", text)
	}

	parsed.Offset = uint64(offset)
	return parsed, nil
}

func parseSum(text string) (int64, error) {
	var sum int64
	for strings.TrimSpace(text) != "" {
		match := offsetPattern.FindStringSubmatch(text)
		if match == nil {
			return 0, fmt.Errorf("%q is not an address or offset Hexolium understands", strings.TrimSpace(text))
		}

		digits := strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(match[2], "$"), "0x"), "0X")
		number, err := strconv.ParseInt(digits, 16, 64)
		if err != nil {
			return 0, fmt.Errorf("%q is not a hexadecimal number or refers to a script", match[2])
		}

		if match[1] == "-" {
			number = -number
		}

		sum += number
		text = text[len(match[0]):]
	}

	return sum, nil
}
