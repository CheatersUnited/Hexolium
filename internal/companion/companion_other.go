//go:build !windows

package companion

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const agentName = "hexolium-agent.exe"

//go:embed all:files
var files embed.FS

func Locate(executable, cache string) (Agent, error) {
	content, err := files.ReadFile("files/" + agentName)
	if errors.Is(err, fs.ErrNotExist) {
		return Agent{Path: filepath.Join(filepath.Dir(executable), agentName)}, nil
	}

	if err != nil {
		return Agent{}, err
	}

	path, err := extract(cache, content)
	return Agent{Path: path}, err
}

func Requested() bool {
	return false
}

func Serve() error {
	return errors.ErrUnsupported
}

func extract(cache string, content []byte) (string, error) {
	hash := sha256.Sum256(content)
	parent := filepath.Join(cache, "agent")
	name := hex.EncodeToString(hash[:8])
	path := filepath.Join(parent, name, agentName)
	existing, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(existing, content) {
		if err := write(path, content); err != nil {
			return "", err
		}
	}

	return path, removeOthers(parent, name)
}

func write(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	temporary := path + ".new"
	if err := os.WriteFile(temporary, content, 0o755); err != nil {
		return err
	}

	return os.Rename(temporary, path)
}

func removeOthers(parent, name string) error {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if entry.Name() != name {
			err = errors.Join(err, os.RemoveAll(filepath.Join(parent, entry.Name())))
		}
	}

	return err
}
