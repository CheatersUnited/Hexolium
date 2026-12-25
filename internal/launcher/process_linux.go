package launcher

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type process struct {
	id          int
	executable  string
	program     string
	environment map[string]string
}

func scan() ([]process, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}

	var processes []process
	for _, entry := range entries {
		id, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}

		if found, ok := readProcess(id); ok {
			processes = append(processes, found)
		}
	}

	return processes, nil
}

func readProcess(id int) (process, bool) {
	directory := filepath.Join("/proc", strconv.Itoa(id))
	executable, err := os.Readlink(filepath.Join(directory, "exe"))
	if err != nil || !strings.HasPrefix(filepath.Base(executable), "wine") {
		return process{}, false
	}

	environment, err := os.ReadFile(filepath.Join(directory, "environ"))
	if err != nil {
		return process{}, false
	}

	commandLine, err := os.ReadFile(filepath.Join(directory, "cmdline"))
	if err != nil {
		return process{}, false
	}

	program, _, _ := bytes.Cut(commandLine, []byte{0})
	return process{
		id:          id,
		executable:  strings.TrimSuffix(executable, " (deleted)"),
		program:     strings.TrimSpace(strings.ReplaceAll(string(program), `\`, "/")),
		environment: parseEnvironment(environment),
	}, true
}

func parseEnvironment(content []byte) map[string]string {
	environment := map[string]string{}
	for _, entry := range bytes.Split(content, []byte{0}) {
		if name, value, ok := strings.Cut(string(entry), "="); ok && name != "" {
			environment[name] = value
		}
	}

	return environment
}

func (process process) isServer() bool {
	return strings.HasPrefix(filepath.Base(process.executable), "wineserver")
}

func (process process) prefix() string {
	return filepath.Clean(process.environment["WINEPREFIX"])
}

func findGame(processes []process, executable string) (process, process, error) {
	var games []process
	for _, candidate := range processes {
		if !candidate.isServer() && strings.EqualFold(filepath.Base(candidate.program), executable) {
			games = append(games, candidate)
		}
	}

	switch len(games) {
	case 0:
		return process{}, process{}, fmt.Errorf("%s is not running", executable)
	case 1:
	default:
		return process{}, process{}, fmt.Errorf("%s is running %d times", executable, len(games))
	}

	for _, candidate := range processes {
		if candidate.isServer() && candidate.prefix() == games[0].prefix() {
			return games[0], candidate, nil
		}
	}

	return process{}, process{}, fmt.Errorf("wineserver of %s was not found", executable)
}
