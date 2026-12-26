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

const (
	agentName  = "hexolium-agent.exe"
	nativeName = "hexolium-agent"
)

//go:embed all:files
var files embed.FS

func Locate(executable string) (Agent, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return Agent{}, err
	}

	data, err := dataDirectory()
	if err != nil {
		return Agent{}, err
	}

	agent, agentError := locate(executable, filepath.Join(cache, "hexolium", "agent"), agentName)
	native, nativeError := locate(executable, filepath.Join(data, "hexolium", "agent"), nativeName)
	return Agent{Path: agent, Native: native}, errors.Join(agentError, nativeError)
}

func dataDirectory() (string, error) {
	if data := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(data) {
		return data, nil
	}

	home, err := os.UserHomeDir()
	return filepath.Join(home, ".local", "share"), err
}

func locate(executable, directory, name string) (string, error) {
	content, err := files.ReadFile("files/" + name)
	if errors.Is(err, fs.ErrNotExist) {
		return filepath.Join(filepath.Dir(executable), name), nil
	}

	if err != nil {
		return "", err
	}

	return extract(directory, name, content)
}

func Requested() bool {
	return false
}

func Serve() error {
	return errors.ErrUnsupported
}

func extract(parent, name string, content []byte) (string, error) {
	hash := sha256.Sum256(content)
	version := hex.EncodeToString(hash[:8])
	path := filepath.Join(parent, version, name)
	existing, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(existing, content) {
		if err := write(path, content); err != nil {
			return "", err
		}
	}

	return path, removeOthers(parent, version)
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
