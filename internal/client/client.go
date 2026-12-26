package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/discovery"
	"github.com/CheatersUnited/Hexolium/catalyst/engine"
	"github.com/CheatersUnited/Hexolium/catalyst/memory"
	"github.com/CheatersUnited/Hexolium/catalyst/search"
	"github.com/CheatersUnited/Hexolium/internal/protocol"
)

const (
	requestTimeout  = 30 * time.Second
	shutdownTimeout = 5 * time.Second
	busyTimeout     = 30 * time.Second
	analysisTimeout = 5 * time.Minute
)

var ErrAgentStopped = errors.New("agent has stopped")

type Client struct {
	mutex     sync.Mutex
	command   *exec.Cmd
	input     io.WriteCloser
	responses chan protocol.Response
	done      chan struct{}
	pending   atomic.Bool
	exitError error
	nextID    uint64
}

func Start(command *exec.Cmd) (*Client, error) {
	input, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}

	output, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}

	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("start agent: %w", err)
	}

	client := &Client{
		command:   command,
		input:     input,
		responses: make(chan protocol.Response, 1),
		done:      make(chan struct{}),
	}

	go client.receive(output)
	return client, nil
}

func (client *Client) Attach(definition definition.Definition) (protocol.AttachResult, error) {
	var result protocol.AttachResult
	err := client.call(protocol.Attach, protocol.AttachParameters{Definition: definition}, &result)
	return result, err
}

func (client *Client) Status() ([]engine.State, error) {
	return client.states(protocol.Status, nil)
}

func (client *Client) Refresh() ([]engine.State, error) {
	return client.states(protocol.Refresh, nil)
}

func (client *Client) Enable(id string, value *float64) ([]engine.State, error) {
	return client.states(protocol.Enable, protocol.CheatParameters{ID: id, Value: value})
}

func (client *Client) Disable(id string) ([]engine.State, error) {
	return client.states(protocol.Disable, protocol.CheatParameters{ID: id})
}

func (client *Client) StartSearch(valueType definition.ValueType, condition search.Condition) (protocol.SearchResult, error) {
	var result protocol.SearchResult
	err := client.call(protocol.StartSearch, protocol.SearchParameters{Type: valueType, Condition: condition}, &result)
	return result, err
}

func (client *Client) NextSearch(condition search.Condition) (protocol.SearchResult, error) {
	var result protocol.SearchResult
	err := client.call(protocol.NextSearch, protocol.SearchParameters{Condition: condition}, &result)
	return result, err
}

func (client *Client) UndoSearch() (protocol.SearchResult, error) {
	var result protocol.SearchResult
	err := client.call(protocol.UndoSearch, nil, &result)
	return result, err
}

func (client *Client) ListMatches(limit int) (protocol.SearchResult, error) {
	var result protocol.SearchResult
	err := client.call(protocol.ListMatches, protocol.MatchesParameters{Limit: limit}, &result)
	return result, err
}

func (client *Client) WatchWrites(address uint64, size, seconds int) ([]memory.Access, error) {
	var accesses []memory.Access
	err := client.call(protocol.WatchWrites, protocol.WatchParameters{Address: address, Size: size, Seconds: seconds}, &accesses)
	return accesses, err
}

func (client *Client) ReadMemory(address uint64, size int) ([]byte, error) {
	var content []byte
	err := client.call(protocol.ReadMemory, protocol.ReadParameters{Address: address, Size: size}, &content)
	return content, err
}

func (client *Client) WriteValue(address uint64, valueType definition.ValueType, value float64) error {
	var written bool
	return client.call(protocol.WriteValue, protocol.WriteParameters{Address: address, Type: valueType, Value: value}, &written)
}

func (client *Client) ReadValues(addresses []uint64, valueType definition.ValueType) ([]*float64, error) {
	var values []*float64
	err := client.call(protocol.ReadValues, protocol.ValuesParameters{Addresses: addresses, Type: valueType}, &values)
	return values, err
}

func (client *Client) FindPaths(address uint64, valueType definition.ValueType) ([]definition.Value, error) {
	var found []definition.Value
	err := client.call(protocol.FindPaths, protocol.PathParameters{Address: address, Type: valueType}, &found)
	return found, err
}

func (client *Client) FindWriters(address uint64, size, seconds int) ([]discovery.Writer, error) {
	var writers []discovery.Writer
	err := client.call(protocol.FindWriters, protocol.WatchParameters{Address: address, Size: size, Seconds: seconds}, &writers)
	return writers, err
}

func (client *Client) LocateValue(place discovery.Place, valueType definition.ValueType) ([]definition.Value, error) {
	var found []definition.Value
	err := client.call(protocol.LocateValue, protocol.LocateValueParameters{Place: place, Type: valueType}, &found)
	return found, err
}

func (client *Client) LocateCode(place discovery.Place, size int) (definition.Patch, error) {
	var found definition.Patch
	err := client.call(protocol.LocateCode, protocol.LocateCodeParameters{Place: place, Size: size}, &found)
	return found, err
}

func (client *Client) Load(cheats []definition.Cheat) ([]engine.State, error) {
	return client.states(protocol.Load, protocol.LoadParameters{Cheats: cheats})
}

func (client *Client) Done() <-chan struct{} {
	return client.done
}

func (client *Client) Close() error {
	client.input.Close()
	limit := shutdownTimeout
	if client.pending.Load() {
		limit = busyTimeout
	}

	select {
	case <-client.done:
		return client.exitError
	case <-time.After(limit):
		client.command.Process.Kill()
		<-client.done
		return errors.New("agent did not stop in time")
	}
}

func (client *Client) states(method protocol.Method, parameters any) ([]engine.State, error) {
	var states []engine.State
	err := client.call(method, parameters, &states)
	return states, err
}

func (client *Client) call(method protocol.Method, parameters, result any) error {
	client.mutex.Lock()
	defer client.mutex.Unlock()
	client.pending.Store(true)
	defer client.pending.Store(false)
	content, err := json.Marshal(parameters)
	if err != nil {
		return err
	}

	client.nextID++
	request := protocol.Request{ID: client.nextID, Method: method, Parameters: content}
	if err := json.NewEncoder(client.input).Encode(request); err != nil {
		return errors.Join(ErrAgentStopped, err)
	}

	limit := requestTimeout
	if method == protocol.FindPaths || method == protocol.FindWriters {
		limit = analysisTimeout
	}

	timeout := time.NewTimer(limit)
	defer timeout.Stop()
	for {
		select {
		case response := <-client.responses:
			if response.ID != request.ID {
				continue
			}

			if response.Error != "" {
				return errors.New(response.Error)
			}

			return json.Unmarshal(response.Result, result)
		case <-client.done:
			return ErrAgentStopped
		case <-timeout.C:
			return fmt.Errorf("agent did not answer the %s request in time", method)
		}
	}
}

func (client *Client) receive(output io.Reader) {
	defer close(client.done)
	decoder := json.NewDecoder(output)
	for {
		var response protocol.Response
		if err := decoder.Decode(&response); err != nil {
			if !errors.Is(err, io.EOF) {
				client.exitError = fmt.Errorf("read agent response: %w", err)
				client.command.Process.Kill()
			}

			break
		}

		client.responses <- response
	}

	client.exitError = errors.Join(client.exitError, client.command.Wait())
}
