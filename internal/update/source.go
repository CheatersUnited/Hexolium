package update

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/endpoint"
)

const responseTimeout = 30 * time.Second

func Configuration(version, address, publicKey string) (updater.Config, error) {
	key, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil || len(key) == 0 {
		return updater.Config{}, fmt.Errorf("the update key is not valid: %w", err)
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = responseTimeout
	provider, err := endpoint.New(endpoint.Config{URL: address, HTTPClient: &http.Client{Transport: transport}})
	if err != nil {
		return updater.Config{}, err
	}

	return updater.Config{
		CurrentVersion: version,
		Providers:      []updater.Provider{provider},
		PublicKey:      key,
		Window:         updater.WindowNone,
	}, nil
}

func Replaceable(executable string) bool {
	probe, err := os.CreateTemp(filepath.Dir(executable), ".hexolium-*")
	if err != nil {
		return false
	}

	probe.Close()
	return os.Remove(probe.Name()) == nil
}
