package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/search"
	"github.com/CheatersUnited/Hexolium/internal/client"
	"github.com/CheatersUnited/Hexolium/internal/protocol"
)

const (
	explorerUsage = `Explore:  search <type> <value|min..max|unknown>, next <value|min..max|changed|unchanged|increased|decreased>, list <limit>,
          watch <address> [size] [seconds], read <address> <size> [file], write <address> <type> <value>, paths <address> <type>`
	defaultWatchSize    = 4
	defaultWatchSeconds = 10
)

var errUsage = errors.New("invalid arguments")

var explorerCommands = map[string]func(*client.Client, []string) error{
	"search": startSearch,
	"next":   nextSearch,
	"list":   listMatches,
	"watch":  watchWrites,
	"read":   readMemory,
	"write":  writeValue,
	"paths":  findPaths,
}

func startSearch(connection *client.Client, arguments []string) error {
	if len(arguments) != 2 {
		return errUsage
	}

	condition := parseCondition(arguments[1])
	result, err := connection.StartSearch(definition.ValueType(arguments[0]), condition)
	return printMatches(result, err)
}

func nextSearch(connection *client.Client, arguments []string) error {
	if len(arguments) != 1 {
		return errUsage
	}

	condition := parseCondition(arguments[0])
	result, err := connection.NextSearch(condition)
	return printMatches(result, err)
}

func listMatches(connection *client.Client, arguments []string) error {
	if len(arguments) != 1 {
		return errUsage
	}

	limit, err := strconv.Atoi(arguments[0])
	if err != nil {
		return errUsage
	}

	return printMatches(connection.ListMatches(limit))
}

func watchWrites(connection *client.Client, arguments []string) error {
	if len(arguments) < 1 || len(arguments) > 3 {
		return errUsage
	}

	address, err := parseAddress(arguments[0])
	if err != nil {
		return err
	}

	numbers := []int{defaultWatchSize, defaultWatchSeconds}
	for index, argument := range arguments[1:] {
		if numbers[index], err = strconv.Atoi(argument); err != nil {
			return errUsage
		}
	}

	accesses, err := connection.WatchWrites(address, numbers[0], numbers[1])
	if err != nil {
		return err
	}

	fmt.Printf("%d instructions wrote to %#x\n", len(accesses), address)
	for _, access := range accesses {
		fmt.Printf("  %d times before %#x (%s+%#x)\n", access.Count, access.NextInstruction, access.Module, access.ModuleOffset)
		fmt.Printf("    before % X\n    after  % X\n    ", access.Before, access.After)
		for _, name := range slices.Sorted(maps.Keys(access.Registers)) {
			fmt.Printf("%s=%x ", name, access.Registers[name])
		}

		fmt.Println()
	}

	return nil
}

func readMemory(connection *client.Client, arguments []string) error {
	if len(arguments) != 2 && len(arguments) != 3 {
		return errUsage
	}

	address, err := parseAddress(arguments[0])
	if err != nil {
		return err
	}

	size, err := strconv.ParseInt(arguments[1], 0, 32)
	if err != nil {
		return errUsage
	}

	content, err := connection.ReadMemory(address, int(size))
	if err != nil {
		return err
	}

	if len(arguments) == 3 {
		return os.WriteFile(arguments[2], content, 0o644)
	}

	for offset := 0; offset < len(content); offset += 16 {
		fmt.Printf("  %#x  % X\n", address+uint64(offset), content[offset:min(offset+16, len(content))])
	}

	return nil
}

func writeValue(connection *client.Client, arguments []string) error {
	if len(arguments) != 3 {
		return errUsage
	}

	address, err := parseAddress(arguments[0])
	if err != nil {
		return err
	}

	value, err := strconv.ParseFloat(arguments[2], 64)
	if err != nil {
		return errUsage
	}

	return connection.WriteValue(address, definition.ValueType(arguments[1]), value)
}

func findPaths(connection *client.Client, arguments []string) error {
	if len(arguments) != 2 {
		return errUsage
	}

	address, err := parseAddress(arguments[0])
	if err != nil {
		return err
	}

	found, err := connection.FindPaths(address, definition.ValueType(arguments[1]))
	if err != nil {
		return err
	}

	fmt.Printf("%d paths\n", len(found))
	for _, value := range found {
		fmt.Printf("  %#x  %s %s+%d  %s\n", value.Pointers, value.Resolution, value.Location.Module, value.Location.Offset, value.Location.Signature)
	}

	return nil
}

func parseCondition(text string) search.Condition {
	if value, err := strconv.ParseFloat(text, 64); err == nil {
		return search.Condition{Comparison: search.Exact, Value: value}
	}

	if first, second, ok := strings.Cut(text, ".."); ok {
		minimum, minimumError := strconv.ParseFloat(first, 64)
		maximum, maximumError := strconv.ParseFloat(second, 64)
		if minimumError == nil && maximumError == nil {
			return search.Condition{Comparison: search.Between, Value: minimum, Maximum: maximum}
		}
	}

	return search.Condition{Comparison: search.Comparison(text)}
}

func parseAddress(text string) (uint64, error) {
	address, err := strconv.ParseUint(text, 0, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not an address", text)
	}

	return address, nil
}

func printMatches(result protocol.SearchResult, err error) error {
	if err != nil {
		return err
	}

	fmt.Printf("%d matches\n", result.Count)
	for _, match := range result.Matches {
		fmt.Printf("  %#x  %v\n", match.Address, match.Value)
	}

	return nil
}
