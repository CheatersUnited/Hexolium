package signature

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
)

const minimumKnownBytes = 4

type Signature struct {
	values      []byte
	known       []bool
	anchor      []byte
	anchorIndex int
}

func Parse(text string) (Signature, error) {
	fields := strings.Fields(text)
	parsed := Signature{values: make([]byte, len(fields)), known: make([]bool, len(fields))}
	knownBytes := 0
	for index, field := range fields {
		if field == "?" || field == "??" {
			continue
		}

		decoded, err := hex.DecodeString(field)
		if err != nil || len(decoded) != 1 {
			return Signature{}, fmt.Errorf("invalid signature byte %q", field)
		}

		parsed.values[index] = decoded[0]
		parsed.known[index] = true
		knownBytes++
	}

	if knownBytes < minimumKnownBytes {
		return Signature{}, errors.New("signature needs at least four known bytes")
	}

	parsed.selectAnchor()
	return parsed, nil
}

func Bytes(text string, offset, size int) ([]byte, bool) {
	parsed, err := Parse(text)
	if err != nil || offset < 0 || size < 1 || offset+size > len(parsed.values) || slices.Contains(parsed.known[offset:offset+size], false) {
		return nil, false
	}

	return bytes.Clone(parsed.values[offset : offset+size]), true
}

func (signature Signature) Length() int {
	return len(signature.values)
}

func (signature Signature) Find(data []byte, limit int) []int {
	var matches []int
	position := signature.anchorIndex
	for len(matches) < limit && position < len(data) {
		found := bytes.Index(data[position:], signature.anchor)
		if found < 0 {
			break
		}

		position += found
		if start := position - signature.anchorIndex; signature.matches(data[start:]) {
			matches = append(matches, start)
		}

		position++
	}

	return matches
}

func (signature Signature) matches(data []byte) bool {
	if len(data) < len(signature.values) {
		return false
	}

	for index, value := range signature.values {
		if signature.known[index] && data[index] != value {
			return false
		}
	}

	return true
}

func (signature *Signature) selectAnchor() {
	start := 0
	for index := 0; index <= len(signature.known); index++ {
		if index < len(signature.known) && signature.known[index] {
			continue
		}

		if index-start > len(signature.anchor) {
			signature.anchor = signature.values[start:index]
			signature.anchorIndex = start
		}

		start = index + 1
	}
}
