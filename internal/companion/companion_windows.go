package companion

import (
	"os"

	"github.com/CheatersUnited/Hexolium/catalyst/memory"
	"github.com/CheatersUnited/Hexolium/internal/agent"
)

const agentArgument = "agent"

func Locate(executable, cache string) (Agent, error) {
	return Agent{Path: executable, Arguments: []string{agentArgument}}, nil
}

func Requested() bool {
	return len(os.Args) == 2 && os.Args[1] == agentArgument
}

func Serve() error {
	server := agent.New(func(executable string) (agent.Target, error) {
		return memory.Open(executable)
	})

	return server.Serve(os.Stdin, os.Stdout)
}
