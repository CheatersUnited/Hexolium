package trainer

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/engine"
	"github.com/CheatersUnited/Hexolium/internal/native"
	"github.com/CheatersUnited/Hexolium/internal/protocol"
)

const (
	defaultInterval = 500 * time.Millisecond
	refreshInterval = 3 * time.Second
	retryInterval   = 3 * time.Second
	maximumAttempts = 5
)

var ErrNotAttached = errors.New("no game is connected")

type Phase string

const (
	Idle       Phase = "idle"
	Connecting Phase = "connecting"
	Connected  Phase = "connected"
	Failed     Phase = "failed"
)

type Session struct {
	Phase      Phase          `json:"phase"`
	Executable string         `json:"executable"`
	Verified   bool           `json:"verified"`
	Build      string         `json:"build"`
	Problem    string         `json:"problem"`
	Protected  bool           `json:"protected"`
	Cheats     []engine.State `json:"cheats"`
}

type Connection interface {
	Attach(definition.Definition) (protocol.AttachResult, error)
	Status() ([]engine.State, error)
	Refresh() ([]engine.State, error)
	Enable(id string, value *float64) ([]engine.State, error)
	Disable(id string) ([]engine.State, error)
	Done() <-chan struct{}
	Close() error
}

type Options struct {
	Definitions func() []definition.Definition
	Running     func(executables []string) []string
	Connect     func(executable string) (Connection, error)
	Changed     func(Session)
	Interval    time.Duration
}

type Trainer struct {
	options    Options
	mutex      sync.Mutex
	session    Session
	connection Connection
	attempts   int
	nextTry    time.Time
	refreshed  time.Time
	restart    atomic.Bool
}

func New(options Options) *Trainer {
	if options.Interval == 0 {
		options.Interval = defaultInterval
	}

	return &Trainer{options: options, session: Session{Phase: Idle, Cheats: []engine.State{}}}
}

func (trainer *Trainer) Run(context context.Context) error {
	ticker := time.NewTicker(trainer.options.Interval)
	defer ticker.Stop()
	for {
		trainer.step()
		select {
		case <-context.Done():
			return trainer.disconnect()
		case <-ticker.C:
		}
	}
}

func (trainer *Trainer) Session() Session {
	trainer.mutex.Lock()
	defer trainer.mutex.Unlock()
	return trainer.session
}

func (trainer *Trainer) Enable(id string, value *float64) error {
	return trainer.change(func(connection Connection) ([]engine.State, error) { return connection.Enable(id, value) })
}

func (trainer *Trainer) Disable(id string) error {
	return trainer.change(func(connection Connection) ([]engine.State, error) { return connection.Disable(id) })
}

func (trainer *Trainer) Restart() {
	trainer.restart.Store(true)
}

func (trainer *Trainer) IsActive(id string) bool {
	return slices.ContainsFunc(trainer.Session().Cheats, func(state engine.State) bool { return state.ID == id && state.Active })
}

func (trainer *Trainer) change(action func(Connection) ([]engine.State, error)) error {
	trainer.mutex.Lock()
	connection := trainer.connection
	trainer.mutex.Unlock()
	if connection == nil {
		return ErrNotAttached
	}

	states, err := action(connection)
	if err != nil {
		return err
	}

	trainer.updateStates(connection, states)
	return nil
}

func (trainer *Trainer) step() {
	if trainer.restart.Swap(false) {
		trainer.disconnect()
		trainer.attempts = 0
		trainer.nextTry = time.Time{}
		trainer.publish(Session{Phase: Idle, Cheats: []engine.State{}})
	}

	trainer.mutex.Lock()
	connection := trainer.connection
	trainer.mutex.Unlock()
	if connection == nil {
		trainer.search()
		return
	}

	select {
	case <-connection.Done():
		trainer.disconnect()
		trainer.publish(Session{Phase: Idle, Cheats: []engine.State{}})
		return
	default:
	}

	request := connection.Status
	unavailable := slices.ContainsFunc(trainer.Session().Cheats, func(state engine.State) bool { return !state.Available })
	if unavailable && time.Since(trainer.refreshed) > refreshInterval {
		trainer.refreshed = time.Now()
		request = connection.Refresh
	}

	if states, err := request(); err == nil {
		trainer.updateStates(connection, states)
	}
}

func (trainer *Trainer) search() {
	definitions := trainer.options.Definitions()
	executables := make([]string, 0, len(definitions))
	for _, entry := range definitions {
		executables = append(executables, entry.Game.Executable)
	}

	running := trainer.options.Running(executables)
	if len(running) == 0 {
		trainer.attempts = 0
		trainer.nextTry = time.Time{}
		trainer.publish(Session{Phase: Idle, Cheats: []engine.State{}})
		return
	}

	if trainer.attempts >= maximumAttempts || time.Now().Before(trainer.nextTry) {
		return
	}

	trainer.attempts++
	index := slices.IndexFunc(definitions, func(entry definition.Definition) bool {
		return entry.Game.Executable == running[0]
	})

	trainer.connect(definitions[index])
}

func (trainer *Trainer) connect(entry definition.Definition) {
	session := Session{Phase: Connecting, Executable: entry.Game.Executable, Cheats: []engine.State{}}
	if trainer.attempts == 1 {
		trainer.publish(session)
	}

	connection, err := trainer.options.Connect(entry.Game.Executable)
	if err != nil {
		trainer.fail(session, err)
		return
	}

	result, err := connection.Attach(entry)
	if err != nil {
		connection.Close()
		trainer.fail(session, err)
		return
	}

	trainer.mutex.Lock()
	trainer.connection = connection
	trainer.mutex.Unlock()
	trainer.attempts = 0
	trainer.refreshed = time.Now()
	session.Phase = Connected
	session.Verified = result.Verified
	session.Build = result.Build
	session.Cheats = result.Cheats
	trainer.publish(session)
}

func (trainer *Trainer) fail(session Session, err error) {
	trainer.nextTry = time.Now().Add(retryInterval)
	session.Phase = Failed
	session.Problem = err.Error()
	session.Protected = errors.Is(err, native.ErrPermission)
	trainer.publish(session)
}

func (trainer *Trainer) disconnect() error {
	trainer.mutex.Lock()
	connection := trainer.connection
	trainer.connection = nil
	trainer.mutex.Unlock()
	if connection == nil {
		return nil
	}

	return connection.Close()
}

func (trainer *Trainer) updateStates(connection Connection, states []engine.State) {
	trainer.mutex.Lock()
	if trainer.connection != connection {
		trainer.mutex.Unlock()
		return
	}

	session := trainer.session
	trainer.mutex.Unlock()
	session.Cheats = states
	trainer.publish(session)
}

func (trainer *Trainer) publish(session Session) {
	trainer.mutex.Lock()
	unchanged := reflect.DeepEqual(trainer.session, session)
	trainer.session = session
	trainer.mutex.Unlock()
	if !unchanged {
		trainer.options.Changed(session)
	}
}
