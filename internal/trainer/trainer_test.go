package trainer

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/engine"
	"github.com/CheatersUnited/Hexolium/internal/protocol"
)

type fakeConnection struct {
	mutex  sync.Mutex
	active bool
	closed bool
	done   chan struct{}
}

func (connection *fakeConnection) Attach(definition.Definition) (protocol.AttachResult, error) {
	states, err := connection.Status()
	return protocol.AttachResult{Verified: true, Build: "test", Cheats: states}, err
}

func (connection *fakeConnection) Status() ([]engine.State, error) {
	connection.mutex.Lock()
	defer connection.mutex.Unlock()
	return []engine.State{{ID: "health", Available: true, Active: connection.active}}, nil
}

func (connection *fakeConnection) Refresh() ([]engine.State, error) {
	return connection.Status()
}

func (connection *fakeConnection) set(active bool) ([]engine.State, error) {
	connection.mutex.Lock()
	connection.active = active
	connection.mutex.Unlock()
	return connection.Status()
}

func (connection *fakeConnection) Enable(string, *float64) ([]engine.State, error) {
	return connection.set(true)
}

func (connection *fakeConnection) Disable(string) ([]engine.State, error) {
	return connection.set(false)
}

func (connection *fakeConnection) Done() <-chan struct{} {
	return connection.done
}

func (connection *fakeConnection) Close() error {
	connection.mutex.Lock()
	defer connection.mutex.Unlock()
	connection.closed = true
	return nil
}

type environment struct {
	mutex   sync.Mutex
	running bool
}

func (environment *environment) set(running bool) {
	environment.mutex.Lock()
	defer environment.mutex.Unlock()
	environment.running = running
}

func (environment *environment) list(executables []string) []string {
	environment.mutex.Lock()
	defer environment.mutex.Unlock()
	if environment.running {
		return executables
	}

	return nil
}

func start(t *testing.T, environment *environment, connect func(string) (Connection, error)) (*Trainer, func()) {
	t.Helper()
	trainer := New(Options{
		Definitions: func() []definition.Definition {
			return []definition.Definition{{Game: definition.Game{Name: "Example", Executable: "example.exe"}}}
		},
		Running:  environment.list,
		Connect:  connect,
		Changed:  func(Session) {},
		Interval: time.Millisecond,
	})

	running, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		trainer.Run(running)
		close(finished)
	}()

	stop := sync.OnceFunc(func() {
		cancel()
		<-finished
	})

	t.Cleanup(stop)
	return trainer, stop
}

func waitForPhase(t *testing.T, trainer *Trainer, phase Phase) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for trainer.Session().Phase != phase {
		if time.Now().After(deadline) {
			t.Fatalf("phase is %s instead of %s", trainer.Session().Phase, phase)
		}

		time.Sleep(time.Millisecond)
	}
}

func TestTrainerFollowsTheGame(t *testing.T) {
	environment := &environment{}
	connection := &fakeConnection{done: make(chan struct{})}
	trainer, stop := start(t, environment, func(string) (Connection, error) { return connection, nil })
	if err := trainer.Enable("health", nil); !errors.Is(err, ErrNotAttached) {
		t.Fatalf("unexpected error %v", err)
	}

	environment.set(true)
	waitForPhase(t, trainer, Connected)
	if err := trainer.Enable("health", nil); err != nil || !trainer.IsActive("health") {
		t.Fatalf("cheat was not enabled: %v", err)
	}

	environment.set(false)
	close(connection.done)
	waitForPhase(t, trainer, Idle)
	stop()
}

func TestStoppingClosesTheConnection(t *testing.T) {
	connection := &fakeConnection{done: make(chan struct{})}
	trainer, stop := start(t, &environment{running: true}, func(string) (Connection, error) { return connection, nil })
	waitForPhase(t, trainer, Connected)
	stop()
	if !connection.closed {
		t.Fatal("connection is still open")
	}
}

func TestFailureIsReportedUntilTheGameCloses(t *testing.T) {
	environment := &environment{running: true}
	trainer, _ := start(t, environment, func(string) (Connection, error) { return nil, errors.New("protected") })
	waitForPhase(t, trainer, Failed)
	if problem := trainer.Session().Problem; problem != "protected" {
		t.Fatalf("unexpected problem %q", problem)
	}

	environment.set(false)
	waitForPhase(t, trainer, Idle)
}

func TestRestartConnectsAgain(t *testing.T) {
	first := &fakeConnection{done: make(chan struct{})}
	connections := make(chan Connection, 2)
	connections <- first
	connections <- &fakeConnection{done: make(chan struct{})}
	trainer, stop := start(t, &environment{running: true}, func(string) (Connection, error) { return <-connections, nil })
	waitForPhase(t, trainer, Connected)
	if err := trainer.Enable("health", nil); err != nil {
		t.Fatal(err)
	}

	trainer.Restart()
	deadline := time.Now().Add(2 * time.Second)
	for len(connections) > 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}

	waitForPhase(t, trainer, Connected)
	stop()
	if !first.closed || trainer.IsActive("health") {
		t.Fatal("the first connection was not replaced")
	}
}
