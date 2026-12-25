package workshop

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/discovery"
	"github.com/CheatersUnited/Hexolium/catalyst/engine"
	"github.com/CheatersUnited/Hexolium/catalyst/search"
	"github.com/CheatersUnited/Hexolium/internal/protocol"
)

type fakeConnection struct {
	Connection
	started time.Time
	values  map[int64]float64
	loaded  []definition.Cheat
	done    chan struct{}
}

func (connection *fakeConnection) Attach(attached definition.Definition) (protocol.AttachResult, error) {
	states, err := connection.Load(attached.Cheats)
	return protocol.AttachResult{Hash: strings.Repeat("ab", 32), Started: connection.started, Cheats: states}, err
}

func (connection *fakeConnection) Load(cheats []definition.Cheat) ([]engine.State, error) {
	connection.loaded = cheats
	return connection.Status()
}

func (connection *fakeConnection) Status() ([]engine.State, error) {
	states := []engine.State{}
	for _, cheat := range connection.loaded {
		state := engine.State{ID: cheat.ID, Available: true}
		if cheat.Value != nil {
			value := connection.values[cheat.Value.Pointers[0]]
			state.Value = &value
		}

		states = append(states, state)
	}

	return states, nil
}

func (connection *fakeConnection) FindPaths(_ uint64, valueType definition.ValueType) ([]definition.Value, error) {
	var found []definition.Value
	for _, pointer := range []int64{8, 16, 24} {
		found = append(found, definition.Value{
			Location:   definition.Location{Signature: "8B 0D ?? ?? ?? ?? 85 C9", Offset: 2},
			Resolution: definition.Absolute,
			Pointers:   []int64{pointer},
			Type:       valueType,
			Mode:       definition.Freeze,
		})
	}

	return found, nil
}

func (connection *fakeConnection) FindWriters(uint64, int, int) ([]discovery.Writer, error) {
	return []discovery.Writer{{Code: "sub", Count: 2}}, nil
}

func (connection *fakeConnection) Done() <-chan struct{} { return connection.done }

func (connection *fakeConnection) Close() error { return nil }

type bench struct {
	*Workshop
	directory  string
	connection *fakeConnection
	programs   []string
	editing    string
}

func newBench(t *testing.T) *bench {
	t.Helper()
	created := &bench{directory: t.TempDir()}
	created.Workshop = New(Options{
		CheatDirectory:  filepath.Join(created.directory, "cheats"),
		RecordDirectory: filepath.Join(created.directory, "workshop"),
		Installed:       func(appID uint32) (Game, bool) { return Game{Directory: "Example", Build: "77"}, appID == 5 },
		Programs:        func(string) []string { return created.programs },
		Connect:         func(string) (Connection, error) { return created.connection, nil },
		Changed:         func(State) {},
		CheatsChanged:   func() {},
		Editing:         func(executable string) { created.editing = executable },
	})
	return created
}

func (bench *bench) start(minute int, values map[int64]float64) {
	bench.programs = []string{"Example.exe"}
	bench.connection = &fakeConnection{
		started: time.Date(2026, 1, 1, 0, minute, 0, 0, time.UTC),
		values:  values,
		done:    make(chan struct{}),
	}
	bench.step()
	bench.step()
}

func (bench *bench) stop() {
	close(bench.connection.done)
	bench.programs = nil
	bench.step()
}

func TestWrongPathsAreSortedOutAfterARestart(t *testing.T) {
	bench := newBench(t)
	if err := bench.Open("Example", 5, ""); err != nil {
		t.Fatal(err)
	}

	bench.start(1, map[int64]float64{8: 100, 16: 100, 24: 100})
	if state := bench.State(); state.Phase != Connected || bench.editing != "Example.exe" {
		t.Fatalf("unexpected state %+v", state)
	}

	entry, err := bench.FindPaths(search.Match{Address: 4096, Value: 100, Type: definition.Int32})
	if err != nil {
		t.Fatal(err)
	}

	entry.Name = "Infinite Health"
	id, err := bench.SaveCheat(*entry)
	if err != nil || id != "infinite-health" {
		t.Fatalf("unexpected id %q, %v", id, err)
	}

	if state := bench.State(); state.Cheats[0].Check != CheckLater || !state.Tested {
		t.Fatalf("unexpected state %+v", state)
	}

	bench.stop()
	bench.start(2, map[int64]float64{8: 3, 16: 80, 24: 80})
	if check := bench.State().Cheats[0].Check; check != CheckNow {
		t.Fatalf("the cheat should be checked, but it is %s", check)
	}

	if err := bench.ConfirmValue(id, 55); !errors.Is(err, errNoneRemain) {
		t.Fatalf("a wrong number was accepted: %v", err)
	}

	if err := bench.ConfirmValue(id, 80); err != nil {
		t.Fatal(err)
	}

	cheat := bench.State().Cheats[0]
	if cheat.Check != CheckPassed || cheat.Entry.Pointers[0] != 16 || cheat.Entry.Name != "Infinite Health" || *cheat.Value != 80 {
		t.Fatalf("unexpected cheat %+v", cheat)
	}

	published, err := Definition(bench.Workshop)
	if err != nil || published.Builds[0].Label != "Steam build 77" || published.Game.SteamAppID != 5 {
		t.Fatalf("unexpected definition %+v, %v", published, err)
	}

	if drafts := bench.Drafts(); len(drafts) != 1 || drafts[0].CheatCount != 1 {
		t.Fatalf("unexpected drafts %+v", drafts)
	}

	if err := bench.DeleteCheat(id); err != nil || len(bench.Drafts()) != 0 {
		t.Fatalf("the cheat was not deleted: %v", err)
	}
}

func TestManualCheats(t *testing.T) {
	bench := newBench(t)
	if err := bench.Open("Example", 0, "Example.exe"); err != nil {
		t.Fatal(err)
	}

	patch := newEntry(definition.Cheat{Patch: &definition.Patch{}})
	patch.Name = "No damage"
	patch.Signature = "29 41  10 5d c2"
	patch.Original = "29 41 10"
	patch.Replacement = "90 90"
	if _, err := bench.SaveCheat(patch); err == nil {
		t.Fatal("bytes with different lengths were accepted")
	}

	patch.Replacement = "90 90 90"
	for _, expected := range []string{"no-damage", "no-damage-2"} {
		if id, err := bench.SaveCheat(patch); err != nil || id != expected {
			t.Fatalf("unexpected id %q, %v", id, err)
		}
	}

	if _, err := Definition(bench.Workshop); err == nil {
		t.Fatal("untested cheats can be published")
	}

	if _, err := bench.StartSearch("", search.Exact, 5, 0); !errors.Is(err, errNotConnected) {
		t.Fatalf("unexpected problem %v", err)
	}

	if entry := bench.State().Cheats[0].Entry; entry.Signature != "29 41 10 5D C2" || entry.Original != "29 41 10" {
		t.Fatalf("unexpected entry %+v", entry)
	}
}

func TestBrokenFilesAreNotOverwritten(t *testing.T) {
	bench := newBench(t)
	path := filepath.Join(bench.directory, "cheats", "example.json")
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte("{broken"), 0o644)
	if err := bench.Open("Example", 0, "Example.exe"); err == nil {
		t.Fatal("a broken file was ignored")
	}

	if content, _ := os.ReadFile(path); string(content) != "{broken" || bench.State().Phase != Closed {
		t.Fatalf("the file was changed to %q", content)
	}
}
