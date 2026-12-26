package native

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

const (
	protectionPath       = "/proc/sys/kernel/yama/ptrace_scope"
	unprotected          = "0"
	locked               = "3"
	capabilityAttribute  = "security.capability"
	capability           = "cap_sys_ptrace+ep"
	capabilityBufferSize = 64
	capabilityDataSize   = 8
	effectiveCapability  = 1
	dismissedExitCode    = 126
	unauthorizedExitCode = 127
)

var (
	errLocked       = errors.New("this system forbids every program to access the memory of games. The setting kernel.yama.ptrace_scope is 3")
	errUnauthorized = errors.New("the system did not grant access")
)

func Command(helper string) (*exec.Cmd, error) {
	if err := check(protection(), helper); err != nil {
		return nil, err
	}

	command := exec.Command(helper)
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return command, nil
}

func Allow(helper string) error {
	if err := check(protection(), helper); !errors.Is(err, ErrPermission) {
		return err
	}

	setter, err := find("setcap")
	if err != nil {
		return err
	}

	elevator, err := find("pkexec")
	if err != nil {
		return fmt.Errorf("%w. Run this command once: sudo %s %s '%s'", err, setter, capability, helper)
	}

	output, err := exec.Command(elevator, setter, capability, helper).CombinedOutput()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit) && exit.ExitCode() == dismissedExitCode:
		return nil
	case errors.As(err, &exit) && exit.ExitCode() == unauthorizedExitCode:
		return errUnauthorized
	case err != nil:
		return fmt.Errorf("allow access: %w: %s", err, strings.TrimSpace(string(output)))
	default:
		return check(protection(), helper)
	}
}

func check(protection, helper string) error {
	switch protection {
	case "", unprotected:
		return nil
	case locked:
		return errLocked
	}

	if !isCapable(helper) {
		return ErrPermission
	}

	return nil
}

func protection() string {
	content, _ := os.ReadFile(protectionPath)
	return strings.TrimSpace(string(content))
}

func isCapable(helper string) bool {
	content := make([]byte, capabilityBufferSize)
	size, err := unix.Getxattr(helper, capabilityAttribute, content)
	return err == nil && grantsAccess(content[:size])
}

func grantsAccess(attribute []byte) bool {
	if len(attribute) < capabilityDataSize {
		return false
	}

	effective := binary.LittleEndian.Uint32(attribute)&effectiveCapability != 0
	return effective && binary.LittleEndian.Uint32(attribute[4:])&(1<<unix.CAP_SYS_PTRACE) != 0
}

func find(name string) (string, error) {
	for _, candidate := range []string{name, "/usr/sbin/" + name, "/sbin/" + name} {
		if path, err := exec.LookPath(candidate); err == nil {
			return path, nil
		}
	}

	return "", fmt.Errorf("the program %s is not installed", name)
}
