package launcher

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func Command(agent, executable string) (*exec.Cmd, error) {
	command := exec.Command(agent)
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	return command, nil
}
