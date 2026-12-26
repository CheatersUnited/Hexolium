package workshop

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/discovery"
	"github.com/CheatersUnited/Hexolium/catalyst/engine"
	"github.com/CheatersUnited/Hexolium/catalyst/search"
	"github.com/CheatersUnited/Hexolium/internal/cheatengine"
	"github.com/CheatersUnited/Hexolium/internal/native"
	"github.com/CheatersUnited/Hexolium/internal/protocol"
)

const (
	defaultInterval  = 500 * time.Millisecond
	refreshInterval  = 3 * time.Second
	retryInterval    = 3 * time.Second
	maximumAttempts  = 5
	decimalTolerance = 1
	watchSeconds     = 10
)

var (
	errNotConnected = errors.New("start the game first")
	errNotOpen      = errors.New("no game is open in the workshop")
	errUnknownCheat = errors.New("this cheat no longer exists")
	errUnchecked    = errors.New("restart the game and check both cheats before you combine them")
	errNoneRemain   = errors.New("none of the known ways to this value shows that number. Search for the value again")
)

type Phase string

const (
	Closed     Phase = "closed"
	Waiting    Phase = "waiting"
	Connecting Phase = "connecting"
	Connected  Phase = "connected"
	Failed     Phase = "failed"
)

type Check string

const (
	CheckLater  Check = "later"
	CheckNow    Check = "now"
	CheckPassed Check = "passed"
)

type Game struct {
	Name       string `json:"name"`
	AppID      uint32 `json:"appId"`
	Executable string `json:"executable"`
	Directory  string `json:"-"`
	Build      string `json:"-"`
}

type Cheat struct {
	Entry     Entry    `json:"entry"`
	Available bool     `json:"available"`
	Active    bool     `json:"active"`
	Value     *float64 `json:"value"`
	Problem   string   `json:"problem"`
	Check     Check    `json:"check"`
}

type State struct {
	Phase     Phase    `json:"phase"`
	Game      Game     `json:"game"`
	Programs  []string `json:"programs"`
	Problem   string   `json:"problem"`
	Protected bool     `json:"protected"`
	Tested    bool     `json:"tested"`
	Cheats    []Cheat  `json:"cheats"`
}

type Draft struct {
	Game       Game `json:"game"`
	CheatCount int  `json:"cheatCount"`
}

type Writer struct {
	Code  string `json:"code"`
	Count int    `json:"count"`
	Entry *Entry `json:"entry"`
}

type Connection interface {
	Attach(definition.Definition) (protocol.AttachResult, error)
	Status() ([]engine.State, error)
	Refresh() ([]engine.State, error)
	Enable(id string, value *float64) ([]engine.State, error)
	Disable(id string) ([]engine.State, error)
	Load(cheats []definition.Cheat) ([]engine.State, error)
	StartSearch(valueType definition.ValueType, condition search.Condition) (protocol.SearchResult, error)
	NextSearch(condition search.Condition) (protocol.SearchResult, error)
	UndoSearch() (protocol.SearchResult, error)
	ReadValues(addresses []uint64, valueType definition.ValueType) ([]*float64, error)
	WriteValue(address uint64, valueType definition.ValueType, value float64) error
	FindPaths(address uint64, valueType definition.ValueType) ([]definition.Value, error)
	FindWriters(address uint64, size, seconds int) ([]discovery.Writer, error)
	LocateValue(place discovery.Place, valueType definition.ValueType) ([]definition.Value, error)
	LocateCode(place discovery.Place, size int) (definition.Patch, error)
	Done() <-chan struct{}
	Close() error
}

type Options struct {
	CheatDirectory  string
	RecordDirectory string
	Installed       func(appID uint32) (Game, bool)
	Programs        func(directory string) []string
	Connect         func(executable string) (Connection, error)
	Changed         func(State)
	CheatsChanged   func()
	Editing         func(executable string)
	ChooseTable     func() (string, error)
	Interval        time.Duration
}

type Workshop struct {
	options    Options
	store      store
	operation  sync.Mutex
	mutex      sync.Mutex
	phase      Phase
	game       Game
	programs   []string
	problem    string
	protected  bool
	draft      definition.Definition
	records    map[string]record
	states     []engine.State
	candidates []definition.Value
	table      []cheatengine.Entry
	connection Connection
	hash       string
	run        time.Time
	attempts   int
	nextTry    time.Time
	refreshed  time.Time
	published  State
}

func New(options Options) *Workshop {
	if options.Interval == 0 {
		options.Interval = defaultInterval
	}

	return &Workshop{
		options: options,
		store:   store{cheats: options.CheatDirectory, records: options.RecordDirectory},
		phase:   Closed,
	}
}

func Run(context context.Context, workshop *Workshop) error {
	ticker := time.NewTicker(workshop.options.Interval)
	defer ticker.Stop()
	for {
		workshop.step()
		select {
		case <-context.Done():
			return workshop.disconnect()
		case <-ticker.C:
		}
	}
}

func Definition(workshop *Workshop) (definition.Definition, error) {
	workshop.mutex.Lock()
	defer workshop.mutex.Unlock()
	if len(workshop.draft.Cheats) == 0 {
		return definition.Definition{}, errors.New("create a cheat before you publish")
	}

	if len(workshop.draft.Builds) == 0 {
		return definition.Definition{}, errors.New("start the game once, so that Hexolium can note the tested version")
	}

	return workshop.draft, nil
}

func (workshop *Workshop) State() State {
	workshop.mutex.Lock()
	defer workshop.mutex.Unlock()
	return workshop.state()
}

func (workshop *Workshop) Drafts() []Draft {
	drafts := []Draft{}
	for _, entry := range workshop.store.definitions() {
		drafts = append(drafts, Draft{
			Game:       Game{Name: entry.Game.Name, AppID: entry.Game.SteamAppID, Executable: entry.Game.Executable},
			CheatCount: len(entry.Cheats),
		})
	}

	return drafts
}

func (workshop *Workshop) RunningPrograms() []string {
	return append([]string{}, workshop.options.Programs("")...)
}

func (workshop *Workshop) Open(name string, appID uint32, executable string) error {
	workshop.Close()
	game := Game{Name: name, AppID: appID, Executable: executable}
	if installed, ok := workshop.options.Installed(appID); ok {
		game.Directory = installed.Directory
		game.Build = installed.Build
	}

	if executable == "" && game.Directory == "" {
		return errors.New("this game is not installed")
	}

	workshop.mutex.Lock()
	workshop.game = game
	workshop.phase = Waiting
	workshop.mutex.Unlock()
	if executable != "" {
		if err := workshop.SelectProgram(executable); err != nil {
			workshop.Close()
			return err
		}
	}

	workshop.publish()
	return nil
}

func (workshop *Workshop) SelectProgram(executable string) error {
	draft, known, err := workshop.store.load(executable)
	if err != nil {
		return err
	}

	records, err := workshop.store.loadRecords(executable)
	if err != nil {
		return err
	}

	workshop.mutex.Lock()
	if workshop.phase == Closed {
		workshop.mutex.Unlock()
		return errNotOpen
	}

	if known {
		workshop.game.Name = draft.Game.Name
		executable = draft.Game.Executable
	} else {
		draft = definition.Definition{
			FormatVersion: definition.FormatVersion,
			Game:          definition.Game{Name: workshop.game.Name, Executable: executable, SteamAppID: workshop.game.AppID},
		}
	}

	workshop.game.Executable = executable
	workshop.draft = draft
	workshop.records = records
	workshop.programs = nil
	workshop.mutex.Unlock()
	workshop.options.Editing(executable)
	workshop.publish()
	return nil
}

func (workshop *Workshop) Close() {
	workshop.mutex.Lock()
	if workshop.phase == Closed {
		workshop.mutex.Unlock()
		return
	}

	workshop.phase = Closed
	workshop.game = Game{}
	workshop.draft = definition.Definition{}
	workshop.records = nil
	workshop.programs = nil
	workshop.table = nil
	workshop.problem = ""
	workshop.attempts = 0
	workshop.nextTry = time.Time{}
	workshop.mutex.Unlock()
	workshop.disconnect()
	workshop.options.Editing("")
	workshop.publish()
}

func (workshop *Workshop) Retry() {
	workshop.mutex.Lock()
	defer workshop.mutex.Unlock()
	workshop.attempts = 0
	workshop.nextTry = time.Time{}
}

func (workshop *Workshop) RenameGame(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("the game needs a name")
	}

	workshop.operation.Lock()
	defer workshop.operation.Unlock()
	return workshop.change(func(draft *definition.Definition, _ map[string]record) error {
		draft.Game.Name = name
		workshop.game.Name = name
		return nil
	})
}

func (workshop *Workshop) StartSearch(valueType definition.ValueType, comparison search.Comparison, value, maximum float64) (protocol.SearchResult, error) {
	return perform(workshop, func(connection Connection) (protocol.SearchResult, error) {
		return connection.StartSearch(valueType, search.Condition{Comparison: comparison, Value: value, Maximum: maximum})
	})
}

func (workshop *Workshop) NextSearch(comparison search.Comparison, value, maximum float64) (protocol.SearchResult, error) {
	return perform(workshop, func(connection Connection) (protocol.SearchResult, error) {
		return connection.NextSearch(search.Condition{Comparison: comparison, Value: value, Maximum: maximum})
	})
}

func (workshop *Workshop) UndoSearch() (protocol.SearchResult, error) {
	return perform(workshop, Connection.UndoSearch)
}

func (workshop *Workshop) ReadMatches(matches []search.Match) ([]*float64, error) {
	return perform(workshop, func(connection Connection) ([]*float64, error) {
		addresses := map[definition.ValueType][]uint64{}
		positions := map[definition.ValueType][]int{}
		for index, match := range matches {
			addresses[match.Type] = append(addresses[match.Type], match.Address)
			positions[match.Type] = append(positions[match.Type], index)
		}

		values := make([]*float64, len(matches))
		for valueType, group := range addresses {
			read, err := connection.ReadValues(group, valueType)
			if err != nil {
				return nil, err
			}

			for index, value := range read {
				values[positions[valueType][index]] = value
			}
		}

		return values, nil
	})
}

func (workshop *Workshop) WriteMatch(match search.Match, value float64) error {
	_, err := perform(workshop, func(connection Connection) (bool, error) {
		return true, connection.WriteValue(match.Address, match.Type, value)
	})
	return err
}

func (workshop *Workshop) FindPaths(match search.Match) (*Entry, error) {
	found, err := perform(workshop, func(connection Connection) ([]definition.Value, error) {
		return connection.FindPaths(match.Address, match.Type)
	})
	if err != nil || len(found) == 0 {
		return nil, err
	}

	workshop.mutex.Lock()
	workshop.candidates = found
	workshop.mutex.Unlock()
	entry := newEntry(definition.Cheat{Value: &found[0]})
	entry.Default = match.Value
	return &entry, nil
}

func (workshop *Workshop) FindWriters(match search.Match) ([]Writer, error) {
	found, err := perform(workshop, func(connection Connection) ([]discovery.Writer, error) {
		return connection.FindWriters(match.Address, min(match.Type.Size(), 4), watchSeconds)
	})
	if err != nil {
		return nil, err
	}

	writers := make([]Writer, 0, len(found))
	for _, writer := range found {
		converted := Writer{Code: writer.Code, Count: writer.Count}
		if writer.Patch != nil {
			entry := newEntry(definition.Cheat{Patch: writer.Patch})
			converted.Entry = &entry
		}

		writers = append(writers, converted)
	}

	return writers, nil
}

func (workshop *Workshop) SaveCheat(entry Entry) (string, error) {
	cheat, err := entry.cheat()
	if err != nil {
		return "", err
	}

	workshop.operation.Lock()
	defer workshop.operation.Unlock()
	err = workshop.change(func(draft *definition.Definition, records map[string]record) error {
		index := slices.IndexFunc(draft.Cheats, func(existing definition.Cheat) bool { return existing.ID == cheat.ID })
		if cheat.ID == "" {
			cheat.ID = identifier(cheat.Name, draft.Cheats)
			draft.Cheats = append(draft.Cheats, cheat)
			records[cheat.ID] = workshop.newRecord(cheat, workshop.candidates)
			return nil
		}

		if index < 0 {
			return errUnknownCheat
		}

		if !samePlace(draft.Cheats[index], cheat) {
			records[cheat.ID] = workshop.newRecord(cheat, workshop.candidates)
		}

		draft.Cheats[index] = cheat
		return nil
	})
	if err != nil {
		return "", err
	}

	return cheat.ID, workshop.reload()
}

func (workshop *Workshop) DeleteCheat(id string) error {
	workshop.operation.Lock()
	defer workshop.operation.Unlock()
	err := workshop.change(func(draft *definition.Definition, records map[string]record) error {
		draft.Cheats = slices.DeleteFunc(draft.Cheats, func(cheat definition.Cheat) bool { return cheat.ID == id })
		delete(records, id)
		return nil
	})
	if err != nil {
		return err
	}

	return workshop.reload()
}

func (workshop *Workshop) CombineCheats(id, addedID string) error {
	workshop.operation.Lock()
	defer workshop.operation.Unlock()
	err := workshop.change(func(draft *definition.Definition, records map[string]record) error {
		index, added := position(draft.Cheats, id), position(draft.Cheats, addedID)
		if index < 0 || added < 0 || index == added {
			return errUnknownCheat
		}

		if workshop.check(draft.Cheats[index]) != CheckPassed || workshop.check(draft.Cheats[added]) != CheckPassed {
			return errUnchecked
		}

		combined := draft.Cheats[index]
		combined.Additional = append(slices.Clone(combined.Additional), draft.Cheats[added].Effects()...)
		draft.Cheats[index] = combined
		draft.Cheats = slices.Delete(draft.Cheats, added, added+1)
		delete(records, addedID)
		saved := records[id]
		saved.Passed = true
		records[id] = saved
		return nil
	})
	if err != nil {
		return err
	}

	return workshop.reload()
}

func (workshop *Workshop) SeparateCheat(id string) error {
	workshop.operation.Lock()
	defer workshop.operation.Unlock()
	err := workshop.change(func(draft *definition.Definition, records map[string]record) error {
		index := position(draft.Cheats, id)
		if index < 0 {
			return errUnknownCheat
		}

		combined := draft.Cheats[index]
		for number, effect := range combined.Additional {
			created := definition.Cheat{Name: effect.Name, Category: combined.Category, Value: effect.Value, Patch: effect.Patch}
			if created.Name == "" {
				created.Name = fmt.Sprintf("%s %d", combined.Name, number+2)
			}

			created.ID = identifier(created.Name, draft.Cheats)
			draft.Cheats = append(draft.Cheats, created)
			records[created.ID] = record{Run: records[id].Run, Passed: true}
		}

		combined.Additional = nil
		draft.Cheats[index] = combined
		return nil
	})
	if err != nil {
		return err
	}

	return workshop.reload()
}

func position(cheats []definition.Cheat, id string) int {
	return slices.IndexFunc(cheats, func(cheat definition.Cheat) bool { return cheat.ID == id })
}

func (workshop *Workshop) SetActive(id string, active bool, value *float64) error {
	states, err := perform(workshop, func(connection Connection) ([]engine.State, error) {
		if active {
			return connection.Enable(id, value)
		}

		return connection.Disable(id)
	})
	if err != nil {
		return err
	}

	workshop.setStates(states)
	return nil
}

func (workshop *Workshop) ConfirmValue(id string, shown float64) error {
	workshop.operation.Lock()
	defer workshop.operation.Unlock()
	workshop.mutex.Lock()
	connection := workshop.connection
	index := slices.IndexFunc(workshop.draft.Cheats, func(cheat definition.Cheat) bool { return cheat.ID == id && cheat.Value != nil })
	var current definition.Value
	var known []definition.Value
	if index >= 0 {
		current = *workshop.draft.Cheats[index].Value
		known = workshop.records[id].Candidates
	}

	workshop.mutex.Unlock()
	if connection == nil {
		return errNotConnected
	}

	if index < 0 {
		return errUnknownCheat
	}

	candidates := []definition.Value{current}
	for _, candidate := range known {
		if !sameValuePlace(candidate, current) {
			candidates = append(candidates, candidate)
		}
	}

	trials := make([]definition.Cheat, 0, len(candidates))
	for position, candidate := range candidates {
		candidate.Default = 0
		candidate.Minimum = nil
		candidate.Maximum = nil
		trials = append(trials, definition.Cheat{ID: fmt.Sprintf("candidate-%d", position), Name: "Candidate", Value: &candidate})
	}

	states, err := connection.Load(trials)
	if err != nil {
		return errors.Join(err, workshop.reload())
	}

	var remaining []definition.Value
	for position, state := range states {
		if state.Value != nil && isShown(*state.Value, shown, current.Type) {
			remaining = append(remaining, candidates[position])
		}
	}

	if len(remaining) == 0 {
		return errors.Join(errNoneRemain, workshop.reload())
	}

	err = workshop.change(func(draft *definition.Definition, records map[string]record) error {
		index := slices.IndexFunc(draft.Cheats, func(cheat definition.Cheat) bool { return cheat.ID == id })
		if index < 0 {
			return errUnknownCheat
		}

		chosen := current
		chosen.Location = remaining[0].Location
		chosen.Resolution = remaining[0].Resolution
		chosen.TrailingBytes = remaining[0].TrailingBytes
		chosen.Pointers = remaining[0].Pointers
		draft.Cheats[index].Value = &chosen
		saved := records[id]
		saved.Candidates = remaining
		saved.Passed = saved.Passed || !saved.Run.Equal(workshop.run)
		records[id] = saved
		return nil
	})
	return errors.Join(err, workshop.reload())
}

func (workshop *Workshop) newRecord(cheat definition.Cheat, candidates []definition.Value) record {
	created := record{Run: workshop.run}
	if cheat.Value != nil && slices.ContainsFunc(candidates, func(candidate definition.Value) bool {
		return sameValuePlace(candidate, *cheat.Value)
	}) {
		created.Candidates = candidates
	}

	return created
}

func (workshop *Workshop) change(apply func(*definition.Definition, map[string]record) error) error {
	workshop.mutex.Lock()
	if workshop.game.Executable == "" {
		workshop.mutex.Unlock()
		return errNotOpen
	}

	draft := workshop.draft
	draft.Cheats = slices.Clone(draft.Cheats)
	records := maps.Clone(workshop.records)
	err := apply(&draft, records)
	if err == nil {
		err = draft.Validate()
	}

	if err == nil {
		err = errors.Join(workshop.store.saveRecords(draft.Game.Executable, records), workshop.store.save(draft))
	}

	if err != nil {
		workshop.mutex.Unlock()
		return err
	}

	workshop.draft = draft
	workshop.records = records
	workshop.mutex.Unlock()
	workshop.options.CheatsChanged()
	workshop.publish()
	return nil
}

func (workshop *Workshop) reload() error {
	workshop.mutex.Lock()
	connection := workshop.connection
	cheats := workshop.draft.Cheats
	workshop.mutex.Unlock()
	if connection == nil {
		return nil
	}

	states, err := connection.Load(cheats)
	if err != nil {
		return err
	}

	workshop.setStates(states)
	return workshop.noteBuild()
}

func (workshop *Workshop) noteBuild() error {
	workshop.mutex.Lock()
	hash := workshop.hash
	available := len(workshop.states) > 0 && len(workshop.states) == len(workshop.draft.Cheats) &&
		!slices.ContainsFunc(workshop.states, func(state engine.State) bool { return !state.Available })
	_, known := workshop.draft.FindBuild(hash)
	label := "Version " + hash[:min(len(hash), 8)]
	if workshop.game.Build != "" {
		label = "Steam build " + workshop.game.Build
	}

	workshop.mutex.Unlock()
	if hash == "" || known || !available {
		return nil
	}

	return workshop.change(func(draft *definition.Definition, _ map[string]record) error {
		draft.Builds = append(slices.Clone(draft.Builds), definition.Build{Hash: hash, Label: label})
		return nil
	})
}

func (workshop *Workshop) step() {
	workshop.mutex.Lock()
	phase, connection, game := workshop.phase, workshop.connection, workshop.game
	workshop.mutex.Unlock()
	if phase == Closed {
		return
	}

	if connection != nil {
		workshop.follow(connection)
		return
	}

	programs := workshop.options.Programs(game.Directory)
	if game.Executable == "" {
		workshop.offer(game, programs)
		return
	}

	if !slices.ContainsFunc(workshop.options.Programs(""), func(program string) bool { return strings.EqualFold(program, game.Executable) }) {
		workshop.mutex.Lock()
		if workshop.phase != Closed {
			workshop.phase = Waiting
			workshop.problem = ""
			workshop.attempts = 0
			workshop.nextTry = time.Time{}
		}

		workshop.mutex.Unlock()
		workshop.publish()
		return
	}

	workshop.connect(game)
}

func (workshop *Workshop) offer(game Game, programs []string) {
	if len(programs) == 1 {
		if err := workshop.SelectProgram(programs[0]); err != nil {
			workshop.fail(game, err)
		}

		return
	}

	workshop.mutex.Lock()
	if workshop.phase != Closed && workshop.game == game {
		workshop.programs = programs
	}

	workshop.mutex.Unlock()
	workshop.publish()
}

func (workshop *Workshop) follow(connection Connection) {
	select {
	case <-connection.Done():
		workshop.disconnect()
		workshop.mutex.Lock()
		if workshop.phase != Closed {
			workshop.phase = Waiting
		}

		workshop.mutex.Unlock()
		workshop.publish()
		return
	default:
	}

	if !workshop.operation.TryLock() {
		return
	}

	defer workshop.operation.Unlock()
	request := connection.Status
	workshop.mutex.Lock()
	unavailable := slices.ContainsFunc(workshop.states, func(state engine.State) bool { return !state.Available })
	if unavailable && time.Since(workshop.refreshed) > refreshInterval {
		workshop.refreshed = time.Now()
		request = connection.Refresh
	}

	workshop.mutex.Unlock()
	if states, err := request(); err == nil {
		workshop.setStates(states)
	}
}

func (workshop *Workshop) connect(game Game) {
	workshop.mutex.Lock()
	if workshop.phase == Closed || workshop.game != game || workshop.attempts >= maximumAttempts || time.Now().Before(workshop.nextTry) {
		workshop.mutex.Unlock()
		return
	}

	workshop.attempts++
	if workshop.phase != Failed {
		workshop.phase = Connecting
	}

	draft := workshop.draft
	workshop.mutex.Unlock()
	workshop.publish()
	connection, err := workshop.options.Connect(game.Executable)
	if err != nil {
		workshop.fail(game, err)
		return
	}

	workshop.operation.Lock()
	defer workshop.operation.Unlock()
	result, err := connection.Attach(draft)
	if err != nil {
		connection.Close()
		workshop.fail(game, err)
		return
	}

	workshop.mutex.Lock()
	if workshop.phase == Closed || workshop.game != game {
		workshop.mutex.Unlock()
		connection.Close()
		return
	}

	workshop.connection = connection
	workshop.phase = Connected
	workshop.problem = ""
	workshop.attempts = 0
	workshop.hash = result.Hash
	workshop.run = result.Started
	workshop.states = result.Cheats
	workshop.candidates = nil
	workshop.refreshed = time.Now()
	workshop.mutex.Unlock()
	if err := workshop.reload(); err != nil {
		workshop.mutex.Lock()
		workshop.problem = err.Error()
		workshop.mutex.Unlock()
	}

	workshop.publish()
}

func (workshop *Workshop) fail(game Game, err error) {
	workshop.mutex.Lock()
	if workshop.phase != Closed && workshop.game == game {
		workshop.phase = Failed
		workshop.problem = err.Error()
		workshop.protected = errors.Is(err, native.ErrPermission)
		workshop.nextTry = time.Now().Add(retryInterval)
	}

	workshop.mutex.Unlock()
	workshop.publish()
}

func (workshop *Workshop) disconnect() error {
	workshop.mutex.Lock()
	connection := workshop.connection
	workshop.connection = nil
	workshop.states = nil
	workshop.candidates = nil
	workshop.hash = ""
	workshop.run = time.Time{}
	workshop.mutex.Unlock()
	if connection == nil {
		return nil
	}

	return connection.Close()
}

func (workshop *Workshop) setStates(states []engine.State) {
	workshop.mutex.Lock()
	if workshop.connection != nil {
		workshop.states = states
	}

	workshop.mutex.Unlock()
	workshop.publish()
}

func (workshop *Workshop) publish() {
	workshop.mutex.Lock()
	state := workshop.state()
	unchanged := reflect.DeepEqual(state, workshop.published)
	workshop.published = state
	workshop.mutex.Unlock()
	if !unchanged {
		workshop.options.Changed(state)
	}
}

func (workshop *Workshop) state() State {
	state := State{
		Phase:     workshop.phase,
		Game:      workshop.game,
		Programs:  append([]string{}, workshop.programs...),
		Problem:   workshop.problem,
		Protected: workshop.phase == Failed && workshop.protected,
		Tested:    len(workshop.draft.Builds) > 0,
		Cheats:    make([]Cheat, 0, len(workshop.draft.Cheats)),
	}
	for _, cheat := range workshop.draft.Cheats {
		converted := Cheat{Entry: newEntry(cheat)}
		for _, current := range workshop.states {
			if current.ID == cheat.ID {
				converted.Available = current.Available
				converted.Active = current.Active
				converted.Value = current.Value
				converted.Problem = current.Problem
			}
		}

		converted.Check = workshop.check(cheat)
		state.Cheats = append(state.Cheats, converted)
	}

	return state
}

func (workshop *Workshop) check(cheat definition.Cheat) Check {
	saved, recorded := workshop.records[cheat.ID]
	restarted := !workshop.run.IsZero() && !saved.Run.Equal(workshop.run)
	available := slices.ContainsFunc(workshop.states, func(state engine.State) bool { return state.ID == cheat.ID && state.Available })
	switch {
	case saved.Passed || !recorded:
		return CheckPassed
	case restarted && cheat.Patch != nil && available:
		return CheckPassed
	case restarted:
		return CheckNow
	default:
		return CheckLater
	}
}

func perform[Result any](workshop *Workshop, action func(Connection) (Result, error)) (Result, error) {
	workshop.operation.Lock()
	defer workshop.operation.Unlock()
	workshop.mutex.Lock()
	connection := workshop.connection
	workshop.mutex.Unlock()
	if connection == nil {
		var empty Result
		return empty, errNotConnected
	}

	return action(connection)
}

func samePlace(left, right definition.Cheat) bool {
	if left.Value != nil && right.Value != nil {
		return sameValuePlace(*left.Value, *right.Value)
	}

	return left.Patch != nil && right.Patch != nil && reflect.DeepEqual(left.Patch, right.Patch)
}

func sameValuePlace(left, right definition.Value) bool {
	return left.Location == right.Location && left.Resolution == right.Resolution && left.TrailingBytes == right.TrailingBytes &&
		left.Type == right.Type && slices.Equal(left.Pointers, right.Pointers)
}

func isShown(value, shown float64, valueType definition.ValueType) bool {
	if valueType == definition.Float32 || valueType == definition.Float64 {
		return math.Abs(value-shown) < decimalTolerance
	}

	return value == shown
}
