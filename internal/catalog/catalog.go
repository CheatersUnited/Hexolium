package catalog

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/exchange"
)

type Origin string

const (
	Local   Origin = "local"
	Bundled Origin = "bundled"
	Online  Origin = "online"
)

type Pack struct {
	ID         string
	Origin     Origin
	Version    int32
	Verified   bool
	Creator    exchange.Creator
	UpdatedAt  *time.Time
	Definition definition.Definition
}

type Preference struct {
	PackID           string
	FavoriteCreators []string
}

var creators = map[Origin]exchange.Creator{
	Local:   {ID: "local", Name: "Your own cheats"},
	Bundled: {ID: "cheatersunited", Name: "CheatersUnited"},
}

func FromFiles(source fs.FS, origin Origin) ([]Pack, error) {
	names, err := fs.Glob(source, "*.json")
	if err != nil {
		return nil, err
	}

	var packs []Pack
	var problems []error
	for _, name := range names {
		content, err := fs.ReadFile(source, name)
		if err != nil {
			problems = append(problems, err)
			continue
		}

		parsed, err := definition.Parse(content)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", name, err))
			continue
		}

		id := string(origin) + ":" + strings.TrimSuffix(name, ".json")
		packs = append(packs, Pack{ID: id, Origin: origin, Verified: origin == Bundled, Creator: creators[origin], Definition: parsed})
	}

	return packs, errors.Join(problems...)
}

func FromExchange(received exchange.Catalog) ([]Pack, error) {
	var packs []Pack
	var problems []error
	for _, entry := range received.Packs {
		parsed, err := definition.Parse(entry.Definition)
		if err != nil {
			problems = append(problems, fmt.Errorf("pack %s: %w", entry.ID, err))
			continue
		}

		updatedAt := entry.UpdatedAt
		packs = append(packs, Pack{
			ID:         entry.ID,
			Origin:     Online,
			Version:    entry.Version,
			Verified:   entry.Verified,
			Creator:    entry.Creator,
			UpdatedAt:  &updatedAt,
			Definition: parsed,
		})
	}

	return packs, errors.Join(problems...)
}

func Newest(packs []Pack, unverified bool) []Pack {
	positions := map[string]int{}
	var newest []Pack
	for _, pack := range packs {
		if !pack.Verified && !unverified {
			continue
		}

		position, known := positions[pack.ID]
		if !known {
			positions[pack.ID] = len(newest)
			newest = append(newest, pack)
		} else if pack.Version > newest[position].Version {
			newest[position] = pack
		}
	}

	return newest
}

func ForGame(packs []Pack, executable string) []Pack {
	var matching []Pack
	for _, pack := range packs {
		if strings.EqualFold(pack.Definition.Game.Executable, executable) {
			matching = append(matching, pack)
		}
	}

	slices.SortStableFunc(matching, func(left, right Pack) int {
		if order := cmp.Compare(rank(left), rank(right)); order != 0 || left.UpdatedAt == nil || right.UpdatedAt == nil {
			return order
		}

		return right.UpdatedAt.Compare(*left.UpdatedAt)
	})

	return matching
}

func Choose(packs []Pack, preference Preference) Pack {
	conditions := []func(Pack) bool{
		func(pack Pack) bool { return pack.ID == preference.PackID },
		func(pack Pack) bool { return pack.Origin == Local },
		func(pack Pack) bool { return slices.Contains(preference.FavoriteCreators, pack.Creator.ID) },
	}

	for _, matches := range conditions {
		if index := slices.IndexFunc(packs, matches); index >= 0 {
			return packs[index]
		}
	}

	return packs[0]
}

func rank(pack Pack) int {
	if pack.Origin == Online && !pack.Verified {
		return 3
	}

	return slices.Index([]Origin{Local, Bundled, Online}, pack.Origin)
}
