package main

import (
	"fmt"
	"os"

	"github.com/CheatersUnited/Hexolium/catalyst/memory"
	"github.com/CheatersUnited/Hexolium/internal/agent"
)

func main() {
	server := agent.New(func(executable string) (agent.Target, error) {
		return memory.Open(executable)
	})

	if err := server.Serve(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
