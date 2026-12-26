//go:build proton && linux

package proton

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/discovery"
	"github.com/CheatersUnited/Hexolium/catalyst/engine"
	"github.com/CheatersUnited/Hexolium/catalyst/search"
	"github.com/CheatersUnited/Hexolium/internal/client"
	"github.com/CheatersUnited/Hexolium/internal/launcher"
	"github.com/CheatersUnited/Hexolium/internal/protocol"
)

const (
	targetSeconds     = "50"
	discoveryAttempts = 3
)

type variant struct {
	bits      string
	container bool
	native    bool
}

type sample struct {
	health  int
	stamina float64
	ammo    int
}

type target struct {
	log    string
	closed chan struct{}
}

func (target *target) read(t *testing.T) (sample, int) {
	t.Helper()
	content, err := os.ReadFile(target.log)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}

	lines := strings.Split(string(content), "\n")
	count := len(lines) - 1
	if count == 0 {
		return sample{}, 0
	}

	var latest sample
	if _, err := fmt.Sscanf(lines[count-1], "health=%d stamina=%f ammo=%d", &latest.health, &latest.stamina, &latest.ammo); err != nil {
		t.Fatalf("read target output %q: %v", lines[count-1], err)
	}

	return latest, count
}

func (target *target) after(t *testing.T, samples int) sample {
	t.Helper()
	_, start := target.read(t)
	waitFor(t, 20*time.Second, "new target output", func() bool {
		_, count := target.read(t)
		return count >= start+samples
	})

	latest, _ := target.read(t)
	return latest
}

func TestCatalystInsideProton(t *testing.T) {
	distribution, err := filepath.Abs("../../dist")
	if err != nil {
		t.Fatal(err)
	}

	for _, variant := range []variant{
		{bits: "32", container: true},
		{bits: "64", container: true},
		{bits: "32", container: false},
	} {
		t.Run(fmt.Sprintf("%s bit, container %t", variant.bits, variant.container), func(t *testing.T) {
			t.Parallel()
			verify(t, distribution, variant)
		})
	}
}

func TestCatalystOnLinux(t *testing.T) {
	distribution, err := filepath.Abs("../../dist")
	if err != nil {
		t.Fatal(err)
	}

	for _, bits := range []string{"32", "64"} {
		t.Run(bits+" bit", func(t *testing.T) {
			t.Parallel()
			verify(t, distribution, variant{bits: bits, native: true})
		})
	}
}

func verify(t *testing.T, distribution string, variant variant) {
	content, err := os.ReadFile("../target/target" + variant.bits + ".json")
	if err != nil {
		t.Fatal(err)
	}

	cheats, err := definition.Parse(content)
	if err != nil {
		t.Fatal(err)
	}

	if variant.native {
		cheats.Game.Executable = strings.TrimSuffix(cheats.Game.Executable, ".exe")
	}

	program, err := os.ReadFile(filepath.Join(distribution, cheats.Game.Executable))
	if err != nil {
		t.Fatal(err)
	}

	directory := distribution
	if variant.native {
		directory = filepath.Join(distribution, "steamapps", "common", "Target "+variant.bits)
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	} else {
		cheats.Game.Executable = fmt.Sprintf("target%s-%t.exe", variant.bits, variant.container)
	}

	path := filepath.Join(directory, cheats.Game.Executable)
	if err := os.WriteFile(path, program, 0o755); err != nil {
		t.Fatal(err)
	}

	running := startTarget(t, distribution, path, variant)
	connection := attach(t, distribution, cheats)
	for _, state := range mustStates(t)(connection.Status()) {
		if state.Available == (state.ID == "missing") {
			t.Fatalf("unexpected availability %+v", state)
		}
	}

	before := running.after(t, 3)
	if running.after(t, 3).health >= before.health {
		t.Fatal("target does not lose health on its own")
	}

	verifyDiscovery(t, connection, running)
	verifyCreation(t, connection, running)
	verifyAddresses(t, connection, running)
	verifyModes(t, connection, running, cheats.Cheats)
	mustStates(t)(connection.Load(cheats.Cheats))
	mustStates(t)(connection.Enable("no-damage", nil))
	health := 4321.0
	mustStates(t)(connection.Enable("health", &health))
	mustStates(t)(connection.Enable("stamina", nil))
	mustStates(t)(connection.Enable("ammo", nil))
	protected := running.after(t, 85)
	if protected.health != 4321 || protected.stamina < 999 || protected.ammo != 999 {
		t.Fatalf("cheats are not effective: %+v", protected)
	}

	if err := connection.Close(); err != nil {
		t.Fatal(err)
	}

	before = running.after(t, 2)
	after := running.after(t, 5)
	if after.health >= before.health || after.stamina >= before.stamina {
		t.Fatalf("game was not restored: %+v became %+v", before, after)
	}

	second := attach(t, distribution, cheats)
	select {
	case <-running.closed:
	case <-time.After(30 * time.Second):
		t.Fatal("target did not exit while an agent was attached")
	}

	select {
	case <-second.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("agent survived the game")
	}
}

func verifyModes(t *testing.T, connection *client.Client, running *target, cheats []definition.Cheat) {
	t.Helper()
	index := slices.IndexFunc(cheats, func(cheat definition.Cheat) bool { return cheat.ID == "ammo" })
	health := slices.IndexFunc(cheats, func(cheat definition.Cheat) bool { return cheat.ID == "health" })
	add, limit, other := *cheats[index].Value, *cheats[index].Value, *cheats[health].Value
	add.Mode, add.Default, add.Maximum = definition.Add, 1000, nil
	limit.Mode, limit.Default = definition.AtMost, 40
	other.Mode, other.Default = definition.AtLeast, 200000
	patch := *cheats[slices.IndexFunc(cheats, func(cheat definition.Cheat) bool { return cheat.Patch != nil })].Patch
	mustStates(t)(connection.Load([]definition.Cheat{
		{ID: "more", Name: "More ammo", Value: &add},
		{ID: "combined", Name: "Combined", Value: &limit, Additional: []definition.Effect{{Value: &other}, {Patch: &patch}}},
	}))
	before := running.after(t, 2).ammo
	mustStates(t)(connection.Enable("more", nil))
	if reached := running.after(t, 2).ammo; reached != before+1000 {
		t.Fatalf("ammo went from %d to %d", before, reached)
	}

	mustStates(t)(connection.Enable("combined", nil))
	if reached := running.after(t, 4); reached.ammo != 40 || reached.health != 200000 {
		t.Fatalf("the combined cheat is not effective: %+v", reached)
	}

	mustStates(t)(connection.Disable("combined"))
}

func verifyDiscovery(t *testing.T, connection *client.Client, running *target) {
	t.Helper()
	for range discoveryAttempts {
		if _, ok := traceHealth(t, connection, running); ok {
			return
		}
	}

	t.Fatal("health was not traced to the damage code")
}

func verifyCreation(t *testing.T, connection *client.Client, running *target) {
	t.Helper()
	for range discoveryAttempts {
		address, ok := traceHealth(t, connection, running)
		if !ok {
			continue
		}

		paths, err := connection.FindPaths(address, definition.Int32)
		if err != nil {
			t.Fatal(err)
		}

		writers, err := connection.FindWriters(address, 4, 1)
		if err != nil {
			t.Fatal(err)
		}

		if len(paths) == 0 || len(writers) == 0 || writers[0].Patch == nil {
			t.Logf("the player moved during the analysis: %d paths, writers %+v", len(paths), writers)
			continue
		}

		t.Logf("created %+v and %+v", paths[0], *writers[0].Patch)
		paths[0].Mode = definition.Set
		mustStates(t)(connection.Load([]definition.Cheat{
			{ID: "created-value", Name: "Created value", Value: &paths[0]},
			{ID: "created-patch", Name: "Created patch", Patch: writers[0].Patch},
		}))
		health := 7654.0
		mustStates(t)(connection.Enable("created-patch", nil))
		mustStates(t)(connection.Enable("created-value", &health))
		if reached := running.after(t, 85); reached.health != 7654 {
			t.Fatalf("created cheats do not survive a moved player: %+v", reached)
		}

		return
	}

	t.Fatal("no cheats were created from the health address")
}

func verifyAddresses(t *testing.T, connection *client.Client, running *target) {
	t.Helper()
	mustStates(t)(connection.Load(nil))
	for range discoveryAttempts {
		address, ok := traceHealth(t, connection, running)
		if !ok {
			continue
		}

		accesses, err := connection.WatchWrites(address, 4, 1)
		if err != nil {
			t.Fatal(err)
		}

		if len(accesses) == 0 {
			continue
		}

		access := accesses[0]
		module := access.NextInstruction - access.ModuleOffset
		code := access.NextInstruction - 4
		content, err := connection.ReadMemory(code-4, 4)
		if err != nil {
			t.Fatal(err)
		}

		static := uint64(binary.LittleEndian.Uint32(content))
		if strings.Contains(access.Module, "64") {
			static = code + uint64(int64(int32(static)))
		}

		place := discovery.Place{Module: access.Module, Address: static - module, Pointers: []int64{16}}
		values, err := connection.LocateValue(place, definition.Int32)
		if err != nil || len(values) != 2 || values[0].Location.Fixed() || !values[1].Location.Fixed() {
			t.Fatalf("unexpected values %+v, %v", values, err)
		}

		patch, err := connection.LocateCode(discovery.Place{Module: access.Module, Address: code - module}, 4)
		if err != nil || patch.Location.Fixed() || !bytes.Equal(patch.Original, []byte{0x83, 0x68, 0x10, 0x07}) {
			t.Fatalf("unexpected patch %+v, %v", patch, err)
		}

		patch.Replacement = []byte{0x90, 0x90, 0x90, 0x90}
		values[1].Mode = definition.Set
		mustStates(t)(connection.Load([]definition.Cheat{
			{ID: "by-signature", Name: "By signature", Value: &values[0]},
			{ID: "by-address", Name: "By address", Value: &values[1]},
			{ID: "patch", Name: "Patch", Patch: &patch},
		}))
		health := 5432.0
		mustStates(t)(connection.Enable("patch", nil))
		mustStates(t)(connection.Enable("by-address", &health))
		if reached := running.after(t, 3); reached.health != 5432 {
			t.Fatalf("the address does not lead to the health: %+v", reached)
		}

		for _, state := range mustStates(t)(connection.Status())[:2] {
			if state.Value == nil || *state.Value != health {
				t.Fatalf("unexpected value %+v", state)
			}
		}

		return
	}

	t.Fatal("no address of the health was found")
}

func traceHealth(t *testing.T, connection *client.Client, running *target) (uint64, bool) {
	t.Helper()
	if _, err := connection.StartSearch(definition.Int32, search.Condition{Comparison: search.Unknown}); err != nil {
		t.Fatal(err)
	}

	var found protocol.SearchResult
	for range 2 {
		running.after(t, 2)
		var err error
		if found, err = connection.NextSearch(search.Condition{Comparison: search.Decreased}); err != nil {
			t.Fatal(err)
		}
	}

	if narrowed, err := connection.NextSearch(search.Condition{Comparison: search.Exact, Value: -12345}); err != nil || narrowed.Count >= found.Count || !narrowed.Undoable {
		t.Fatalf("unexpected step %+v, %v", narrowed, err)
	}

	if restored, err := connection.UndoSearch(); err != nil || restored.Count != found.Count {
		t.Fatalf("%d instead of %d matches were restored, %v", restored.Count, found.Count, err)
	}

	displayed, _ := running.read(t)
	for _, match := range found.Matches {
		if math.Abs(match.Value-float64(displayed.health)) > 50 {
			continue
		}

		accesses, err := connection.WatchWrites(match.Address, 4, 1)
		if err != nil {
			t.Fatal(err)
		}

		for _, access := range accesses {
			if access.Count > 3 && bytes.HasSuffix(access.Before, []byte{0x83, 0x68, 0x10, 0x07}) {
				t.Logf("found health at %#x, written %d times by %s+%#x", match.Address, access.Count, access.Module, access.ModuleOffset)
				return match.Address, true
			}
		}
	}

	return 0, false
}

func attach(t *testing.T, distribution string, cheats definition.Definition) *client.Client {
	t.Helper()
	var command *exec.Cmd
	if definition.IsLinuxProgram(cheats.Game.Executable) {
		command = exec.Command(filepath.Join(distribution, "hexolium-agent"))
	} else {
		var err error
		if command, err = launcher.Command(filepath.Join(distribution, "hexolium-agent.exe"), cheats.Game.Executable); err != nil {
			t.Fatal(err)
		}
	}

	command.Stderr = os.Stderr
	start := time.Now()
	connection, err := client.Start(command)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { connection.Close() })
	result, err := connection.Attach(cheats)
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("attached in %s, build %s", time.Since(start).Round(time.Millisecond), result.Hash)
	return connection
}

func startTarget(t *testing.T, distribution, path string, variant variant) *target {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}

	steam := setting("STEAM_ROOT", filepath.Join(home, ".local/share/Steam"))
	runtime := setting("STEAM_RUNTIME_PATH", filepath.Join(steam, "steamapps/common/SteamLinuxRuntime_sniper"))
	proton := setting("PROTON_PATH", filepath.Join(steam, "steamapps/common/Proton 10.0"))
	prefix := filepath.Join(distribution, "prefix-"+filepath.Base(path))
	if err := os.MkdirAll(prefix, 0o755); err != nil {
		t.Fatal(err)
	}

	running := &target{log: filepath.Join(prefix, "target.log"), closed: make(chan struct{})}
	if err := os.Remove(running.log); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}

	arguments := []string{filepath.Join(proton, "proton"), "waitforexitandrun",
		path, targetSeconds, "Z:" + running.log}
	if variant.native {
		arguments = []string{path, targetSeconds, running.log}
	}

	if variant.container {
		arguments = append([]string{filepath.Join(runtime, "_v2-entry-point"), "--verb=waitforexitandrun", "--"}, arguments...)
	}

	command := exec.Command(arguments[0], arguments[1:]...)
	command.Env = append(os.Environ(), "STEAM_COMPAT_DATA_PATH="+prefix, "STEAM_COMPAT_CLIENT_INSTALL_PATH="+steam)
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var problems bytes.Buffer
	command.Stderr = &problems
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}

	go func() {
		command.Wait()
		close(running.closed)
	}()

	t.Cleanup(func() {
		select {
		case <-running.closed:
		default:
			syscall.Kill(-command.Process.Pid, syscall.SIGTERM)
			<-running.closed
		}

		if t.Failed() {
			t.Logf("Proton output:\n%s", problems.String())
		}
	})

	waitFor(t, 40*time.Second, "target start", func() bool {
		_, count := running.read(t)
		return count > 0
	})

	return running
}

func setting(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}

	return fallback
}

func mustStates(t *testing.T) func([]engine.State, error) []engine.State {
	return func(states []engine.State, err error) []engine.State {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}

		return states
	}
}

func waitFor(t *testing.T, timeout time.Duration, description string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", description)
		}

		time.Sleep(20 * time.Millisecond)
	}
}
