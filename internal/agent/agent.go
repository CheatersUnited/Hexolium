package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/engine"
	"github.com/CheatersUnited/Hexolium/catalyst/memory"
	"github.com/CheatersUnited/Hexolium/catalyst/search"
	"github.com/CheatersUnited/Hexolium/internal/protocol"
)

type Target interface {
	search.Process
	WatchWrites(address uint64, size int, duration time.Duration) ([]memory.Access, error)
	ImagePath() string
	Hash() (string, error)
	Started() (time.Time, error)
	Wait() error
	Close() error
}

type Opener func(executable string) (Target, error)

type Agent struct {
	open     Opener
	target   Target
	engine   *engine.Engine
	searches []*search.Search
	history  [][]*search.Search
	exited   chan error
}

func New(open Opener) *Agent {
	return &Agent{open: open, exited: make(chan error, 1)}
}

func (agent *Agent) Serve(input io.Reader, output io.Writer) error {
	requests := make(chan protocol.Request)
	failure := make(chan error, 1)
	finished := make(chan struct{})
	defer close(finished)
	go func() {
		decoder := json.NewDecoder(input)
		for {
			var request protocol.Request
			if err := decoder.Decode(&request); err != nil {
				failure <- err
				return
			}

			select {
			case requests <- request:
			case <-finished:
				return
			}
		}
	}()

	encoder := json.NewEncoder(output)
	for {
		select {
		case err := <-agent.exited:
			return err
		case err := <-failure:
			if errors.Is(err, io.EOF) {
				err = nil
			}

			return errors.Join(err, agent.restore())
		case request := <-requests:
			if err := encoder.Encode(agent.respond(request)); err != nil {
				return errors.Join(err, agent.restore())
			}
		}
	}
}

func (agent *Agent) respond(request protocol.Request) protocol.Response {
	response := protocol.Response{ID: request.ID}
	result, err := agent.handle(request)
	if err == nil {
		response.Result, err = json.Marshal(result)
	}

	if err != nil {
		response.Error = err.Error()
	}

	return response
}

func (agent *Agent) handle(request protocol.Request) (any, error) {
	if request.Method == protocol.Attach {
		var parameters protocol.AttachParameters
		if err := json.Unmarshal(request.Parameters, &parameters); err != nil {
			return nil, err
		}

		return agent.attach(parameters)
	}

	if agent.engine == nil {
		return nil, errors.New("no game is attached")
	}

	switch request.Method {
	case protocol.Status:
		return agent.engine.States(), nil
	case protocol.Refresh:
		err := agent.engine.Refresh()
		return agent.engine.States(), err
	case protocol.Enable, protocol.Disable:
		var parameters protocol.CheatParameters
		if err := json.Unmarshal(request.Parameters, &parameters); err != nil {
			return nil, err
		}

		if request.Method == protocol.Disable {
			err := agent.engine.Disable(parameters.ID)
			return agent.engine.States(), err
		}

		err := agent.engine.Enable(parameters.ID, parameters.Value)
		return agent.engine.States(), err
	case protocol.Load:
		var parameters protocol.LoadParameters
		if err := json.Unmarshal(request.Parameters, &parameters); err != nil {
			return nil, err
		}

		return agent.load(parameters.Cheats)
	default:
		return agent.explore(request)
	}
}

func (agent *Agent) attach(parameters protocol.AttachParameters) (result protocol.AttachResult, err error) {
	if agent.engine != nil {
		return result, errors.New("a game is already attached")
	}

	if err := parameters.Definition.Validate(); err != nil {
		return result, err
	}

	target, err := agent.open(parameters.Definition.Game.Executable)
	if err != nil {
		return result, err
	}

	defer func() {
		if err != nil {
			target.Close()
		}
	}()

	modules, err := target.Modules()
	if err != nil {
		return result, err
	}

	if name := detectAntiCheat(modules, target.ImagePath()); name != "" {
		return result, fmt.Errorf("game is protected by %s, Hexolium only supports singleplayer games without anti-cheat", name)
	}

	if result.Hash, err = target.Hash(); err != nil {
		return result, fmt.Errorf("identify game build: %w", err)
	}

	if result.Started, err = target.Started(); err != nil {
		return result, fmt.Errorf("read start time: %w", err)
	}

	created, err := engine.New(target, parameters.Definition.Cheats)
	if err != nil {
		return result, err
	}

	build, verified := parameters.Definition.FindBuild(result.Hash)
	result.Verified = verified
	result.Build = build.Label
	result.Cheats = created.States()
	agent.target = target
	agent.engine = created
	go func() { agent.exited <- target.Wait() }()
	return result, nil
}

func (agent *Agent) load(cheats []definition.Cheat) (any, error) {
	if err := definition.ValidateCheats(cheats); err != nil {
		return nil, err
	}

	if err := agent.engine.Close(); err != nil {
		return nil, err
	}

	created, err := engine.New(agent.target, cheats)
	if err != nil {
		return nil, err
	}

	agent.engine = created
	return created.States(), nil
}

func (agent *Agent) restore() error {
	if agent.engine == nil {
		return nil
	}

	return agent.engine.Close()
}
