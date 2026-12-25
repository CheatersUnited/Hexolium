package launcher

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

var excludedVariables = map[string]bool{
	"LD_PRELOAD":         true,
	"WINEDEBUG":          true,
	"WINESERVERSOCKET":   true,
	"WINELOADERNOEXEC":   true,
	"WINEPRELOADRESERVE": true,
}

func Command(agent, executable string) (*exec.Cmd, error) {
	agent, err := filepath.Abs(agent)
	if err != nil {
		return nil, err
	}

	processes, err := scan()
	if err != nil {
		return nil, err
	}

	game, server, err := findGame(processes, executable)
	if err != nil {
		return nil, err
	}

	root := fmt.Sprintf("/proc/%d/root", game.id)
	if _, err := os.Stat(root + agent); err != nil {
		return nil, fmt.Errorf("agent %s is not visible inside the game container: %w", agent, err)
	}

	wine := filepath.Join(filepath.Dir(server.executable), "wine")
	if _, err := os.Lstat(root + wine); err != nil {
		return nil, fmt.Errorf("find wine of the running game: %w", err)
	}

	environment := []string{"-i"}
	for name, value := range game.environment {
		if !excludedVariables[name] {
			environment = append(environment, name+"="+value)
		}
	}

	environment = append(environment, "WINEDEBUG=-all", wine, agent)
	command := enterNamespaces(game.id, filepath.Dir(agent), environment)
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return command, nil
}

func enterNamespaces(id int, directory string, environment []string) *exec.Cmd {
	target := strconv.Itoa(id)
	var namespaces []string
	if !sharesNamespace(target, "user") {
		namespaces = append(namespaces, "--preserve-credentials", "--user")
	}

	if !sharesNamespace(target, "mnt") {
		namespaces = append(namespaces, "--mount")
	}

	if len(namespaces) == 0 {
		command := exec.Command("/usr/bin/env", environment...)
		command.Dir = directory
		return command
	}

	arguments := append([]string{"--target", target}, namespaces...)
	arguments = append(arguments, "--wdns="+directory, "--", "/usr/bin/env")
	return exec.Command("nsenter", append(arguments, environment...)...)
}

func sharesNamespace(id, kind string) bool {
	own, ownError := os.Readlink("/proc/self/ns/" + kind)
	other, otherError := os.Readlink("/proc/" + id + "/ns/" + kind)
	return ownError == nil && otherError == nil && own == other
}
