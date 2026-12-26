package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/discovery"
	"github.com/CheatersUnited/Hexolium/catalyst/search"
	"github.com/CheatersUnited/Hexolium/internal/protocol"
)

const (
	previewedMatches    = 20
	maximumMatches      = 100000
	maximumWatchSeconds = 20
	maximumReadSize     = 32 << 20
	maximumPatchSize    = 256
	maximumHistorySteps = 20
	maximumHistorySize  = 1 << 30
)

var (
	errNoSearch = errors.New("no search has been started")
	errNoStep   = errors.New("there is no earlier step to return to")
	likelyTypes = []definition.ValueType{definition.Int32, definition.Float32, definition.Float64}
)

func (agent *Agent) explore(request protocol.Request) (any, error) {
	switch request.Method {
	case protocol.StartSearch, protocol.NextSearch:
		var parameters protocol.SearchParameters
		if err := json.Unmarshal(request.Parameters, &parameters); err != nil {
			return nil, err
		}

		return agent.runSearch(request.Method, parameters)
	case protocol.UndoSearch:
		if len(agent.history) == 0 {
			return nil, errNoStep
		}

		last := len(agent.history) - 1
		agent.searches = agent.history[last]
		agent.history = slices.Delete(agent.history, last, last+1)
		return agent.matches(previewedMatches)
	case protocol.ListMatches:
		var parameters protocol.MatchesParameters
		if err := json.Unmarshal(request.Parameters, &parameters); err != nil {
			return nil, err
		}

		return agent.matches(parameters.Limit)
	case protocol.WatchWrites, protocol.FindWriters:
		var parameters protocol.WatchParameters
		if err := json.Unmarshal(request.Parameters, &parameters); err != nil {
			return nil, err
		}

		if parameters.Seconds < 1 || parameters.Seconds > maximumWatchSeconds {
			return nil, fmt.Errorf("watch duration must be between 1 and %d seconds", maximumWatchSeconds)
		}

		accesses, err := agent.target.WatchWrites(parameters.Address, parameters.Size, time.Duration(parameters.Seconds)*time.Second)
		if err != nil || request.Method == protocol.WatchWrites {
			return accesses, err
		}

		return discovery.DescribeWriters(agent.target, accesses)
	case protocol.FindPaths:
		var parameters protocol.PathParameters
		if err := json.Unmarshal(request.Parameters, &parameters); err != nil {
			return nil, err
		}

		return discovery.FindPaths(agent.target, parameters.Address, parameters.Type)
	case protocol.LocateValue:
		var parameters protocol.LocateValueParameters
		if err := json.Unmarshal(request.Parameters, &parameters); err != nil {
			return nil, err
		}

		if parameters.Type.Size() == 0 {
			return nil, errors.New("unknown value type")
		}

		return discovery.LocateValue(agent.target, parameters.Place, parameters.Type)
	case protocol.LocateCode:
		var parameters protocol.LocateCodeParameters
		if err := json.Unmarshal(request.Parameters, &parameters); err != nil {
			return nil, err
		}

		if parameters.Size < 1 || parameters.Size > maximumPatchSize {
			return nil, errors.New("invalid patch size")
		}

		return discovery.LocateCode(agent.target, parameters.Place, parameters.Size)
	case protocol.ReadValues:
		var parameters protocol.ValuesParameters
		if err := json.Unmarshal(request.Parameters, &parameters); err != nil {
			return nil, err
		}

		return agent.readValues(parameters)
	case protocol.ReadMemory:
		var parameters protocol.ReadParameters
		if err := json.Unmarshal(request.Parameters, &parameters); err != nil {
			return nil, err
		}

		if parameters.Size < 1 || parameters.Size > maximumReadSize {
			return nil, errors.New("invalid read size")
		}

		content := make([]byte, parameters.Size)
		err := agent.target.Read(parameters.Address, content)
		return content, err
	case protocol.WriteValue:
		var parameters protocol.WriteParameters
		if err := json.Unmarshal(request.Parameters, &parameters); err != nil {
			return nil, err
		}

		content, err := definition.Value{Type: parameters.Type}.Encode(parameters.Value)
		if err != nil {
			return nil, err
		}

		return true, agent.target.Write(parameters.Address, content)
	default:
		return nil, fmt.Errorf("unknown method %q", request.Method)
	}
}

func (agent *Agent) readValues(parameters protocol.ValuesParameters) (any, error) {
	size := parameters.Type.Size()
	if size == 0 || len(parameters.Addresses) > maximumMatches {
		return nil, errors.New("invalid value request")
	}

	values := make([]*float64, len(parameters.Addresses))
	for index, address := range parameters.Addresses {
		content := make([]byte, size)
		if agent.target.Read(address, content) != nil {
			continue
		}

		if value := parameters.Type.Decode(content); !math.IsNaN(value) && !math.IsInf(value, 0) {
			values[index] = &value
		}
	}

	return values, nil
}

func (agent *Agent) runSearch(method protocol.Method, parameters protocol.SearchParameters) (any, error) {
	if method == protocol.StartSearch {
		if err := agent.startSearches(parameters); err != nil {
			return nil, err
		}

		return agent.matches(previewedMatches)
	}

	if agent.searches == nil {
		return nil, errNoSearch
	}

	keep := sizeOf(agent.searches) <= maximumHistorySize
	remaining := []*search.Search{}
	for _, current := range agent.searches {
		next, err := current.Next(parameters.Condition, keep)
		if err != nil {
			return nil, err
		}

		if next.Count() > 0 {
			remaining = append(remaining, next)
		}
	}

	agent.remember(agent.searches, keep)
	agent.searches = remaining
	return agent.matches(previewedMatches)
}

func (agent *Agent) remember(searches []*search.Search, usable bool) {
	if !usable {
		agent.history = nil
		return
	}

	agent.history = append(agent.history, searches)
	total := 0
	for index, step := range slices.Backward(agent.history) {
		total += sizeOf(step)
		if total > maximumHistorySize || len(agent.history)-index > maximumHistorySteps {
			agent.history = slices.Delete(agent.history, 0, index+1)
			return
		}
	}
}

func sizeOf(searches []*search.Search) int {
	size := 0
	for _, current := range searches {
		size += current.Size()
	}

	return size
}

func (agent *Agent) startSearches(parameters protocol.SearchParameters) error {
	agent.searches = nil
	agent.history = nil
	types := []definition.ValueType{parameters.Type}
	if parameters.Type == "" {
		if parameters.Condition.Comparison == search.Unknown {
			return errors.New("a search for an unknown value needs a value type")
		}

		types = likelyTypes
	}

	started := []*search.Search{}
	for _, valueType := range types {
		if _, err := (definition.Value{Type: valueType}).Encode(parameters.Condition.Value); err != nil && len(types) > 1 {
			continue
		}

		created, err := search.Start(agent.target, valueType, parameters.Condition)
		if err != nil {
			return err
		}

		if created.Count() > 0 {
			started = append(started, created)
		}
	}

	agent.searches = started
	return nil
}

func (agent *Agent) matches(limit int) (any, error) {
	if agent.searches == nil {
		return nil, errNoSearch
	}

	if limit < 1 || limit > maximumMatches {
		return nil, fmt.Errorf("match limit must be between 1 and %d", maximumMatches)
	}

	result := protocol.SearchResult{Matches: []search.Match{}, Undoable: len(agent.history) > 0}
	for _, current := range agent.searches {
		result.Count += current.Count()
		result.Matches = append(result.Matches, current.Matches(limit-len(result.Matches))...)
	}

	return result, nil
}
