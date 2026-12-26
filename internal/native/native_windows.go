package native

import (
	"errors"
	"os/exec"
)

var errUnsupported = errors.New("this game only runs on Linux")

func Command(helper string) (*exec.Cmd, error) {
	return nil, errUnsupported
}

func Allow(helper string) error {
	return errUnsupported
}
