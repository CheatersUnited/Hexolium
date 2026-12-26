package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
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
)

var (
	errNoSearch = errors.New("no search has been started")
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

	remaining := []*search.Search{}
	for _, current := range agent.searches {
		if err := current.Next(parameters.Condition); err != nil {
			return nil, err
		}

		if current.Count() > 0 {
			remaining = append(remaining, current)
		}
	}

	agent.searches = remaining
	return agent.matches(previewedMatches)
}

func (agent *Agent) startSearches(parameters protocol.SearchParameters) error {
	agent.searches = nil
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

	result := protocol.SearchResult{Matches: []search.Match{}}
	for _, current := range agent.searches {
		result.Count += current.Count()
		result.Matches = append(result.Matches, current.Matches(limit-len(result.Matches))...)
	}

	return result, nil
}
