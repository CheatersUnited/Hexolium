package companion

import "os/exec"

type Agent struct {
	Path      string
	Arguments []string
	Native    string
}

func (agent Agent) Apply(command *exec.Cmd) *exec.Cmd {
	command.Args = append(command.Args, agent.Arguments...)
	return command
}
