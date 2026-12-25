package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/search"
	"github.com/CheatersUnited/Hexolium/internal/protocol"
)

const (
	previewedMatches    = 20
	maximumMatches      = 100000
	maximumWatchSeconds = 20
	maximumReadSize     = 32 << 20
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
	case protocol.WatchWrites:
		var parameters protocol.WatchParameters
		if err := json.Unmarshal(request.Parameters, &parameters); err != nil {
			return nil, err
		}

		if parameters.Seconds < 1 || parameters.Seconds > maximumWatchSeconds {
			return nil, fmt.Errorf("watch duration must be between 1 and %d seconds", maximumWatchSeconds)
		}

		return agent.target.WatchWrites(parameters.Address, parameters.Size, time.Duration(parameters.Seconds)*time.Second)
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

func (agent *Agent) runSearch(method protocol.Method, parameters protocol.SearchParameters) (any, error) {
	if method == protocol.StartSearch {
		agent.search = nil
		started, err := search.Start(agent.target, parameters.Type, parameters.Condition)
		if err != nil {
			return nil, err
		}

		agent.search = started
	} else if agent.search == nil {
		return nil, errors.New("no search has been started")
	} else if err := agent.search.Next(parameters.Condition); err != nil {
		return nil, err
	}

	return agent.matches(previewedMatches)
}

func (agent *Agent) matches(limit int) (any, error) {
	if agent.search == nil {
		return nil, errors.New("no search has been started")
	}

	if limit < 1 || limit > maximumMatches {
		return nil, fmt.Errorf("match limit must be between 1 and %d", maximumMatches)
	}

	return protocol.SearchResult{Count: agent.search.Count(), Matches: agent.search.Matches(limit)}, nil
}
