package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/catalyst/engine"
	"github.com/CheatersUnited/Hexolium/internal/client"
	"github.com/CheatersUnited/Hexolium/internal/launcher"
)

func main() {
	agent := flag.String("agent", defaultAgent(), "path to hexolium-agent.exe")
	game := flag.String("game", "", "attach to this executable without a cheat definition")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: catalyst [-agent path] <definition.json> | -game <game.exe>")
		flag.PrintDefaults()
	}

	flag.Parse()
	if (flag.NArg() == 1) == (*game != "") || flag.NArg() > 1 {
		flag.Usage()
		os.Exit(2)
	}

	if err := run(*agent, *game, flag.Arg(0)); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func defaultAgent() string {
	executable, err := os.Executable()
	if err != nil {
		return "hexolium-agent.exe"
	}

	return filepath.Join(filepath.Dir(executable), "hexolium-agent.exe")
}

func load(game, path string) (definition.Definition, error) {
	if game != "" {
		return definition.Definition{
			FormatVersion: definition.FormatVersion,
			Game:          definition.Game{Name: game, Executable: game},
		}, nil
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return definition.Definition{}, err
	}

	return definition.Parse(content)
}

func run(agent, game, path string) error {
	cheats, err := load(game, path)
	if err != nil {
		return err
	}

	command, err := launcher.Command(agent, cheats.Game.Executable)
	if err != nil {
		return err
	}

	command.Stderr = os.Stderr
	connection, err := client.Start(command)
	if err != nil {
		return err
	}

	defer connection.Close()
	result, err := connection.Attach(cheats)
	if err != nil {
		return err
	}

	build := "untested build"
	if result.Verified {
		build = result.Build
	}

	fmt.Printf("Attached to %s (%s)\nSHA-256 %s\n", cheats.Game.Name, build, result.Hash)
	printStates(result.Cheats)
	return interact(connection)
}

func interact(connection *client.Client) error {
	fmt.Println("Commands: status, refresh, on <cheat> [value], off <cheat>, quit")
	fmt.Println(explorerUsage)
	lines := make(chan string)
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
	}()

	for {
		select {
		case <-connection.Done():
			fmt.Println("The game was closed")
			return nil
		case line, open := <-lines:
			if !open || strings.TrimSpace(line) == "quit" {
				return connection.Close()
			}

			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}

			if explore, ok := explorerCommands[fields[0]]; ok {
				if err := explore(connection, fields[1:]); err != nil {
					fmt.Println("Error:", err)
				}

				continue
			}

			states, err := execute(connection, fields)
			if err != nil {
				fmt.Println("Error:", err)
				continue
			}

			printStates(states)
		}
	}
}

func execute(connection *client.Client, fields []string) ([]engine.State, error) {
	if len(fields) == 1 && fields[0] == "status" {
		return connection.Status()
	}

	if len(fields) == 1 && fields[0] == "refresh" {
		return connection.Refresh()
	}

	if len(fields) == 2 && fields[0] == "off" {
		return connection.Disable(fields[1])
	}

	if len(fields) == 2 && fields[0] == "on" {
		return connection.Enable(fields[1], nil)
	}

	if len(fields) == 3 && fields[0] == "on" {
		value, err := strconv.ParseFloat(fields[2], 64)
		if err != nil {
			return nil, fmt.Errorf("%q is not a number", fields[2])
		}

		return connection.Enable(fields[1], &value)
	}

	return nil, fmt.Errorf("unknown command %q", strings.Join(fields, " "))
}

func printStates(states []engine.State) {
	for _, state := range states {
		status := "off"
		if state.Active {
			status = "on"
		} else if !state.Available {
			status = "unavailable"
		}

		value := ""
		if state.Value != nil {
			value = strconv.FormatFloat(*state.Value, 'g', -1, 64)
		}

		fmt.Printf("  %-20s %-12s %-12s %s\n", state.ID, status, value, state.Problem)
	}
}
