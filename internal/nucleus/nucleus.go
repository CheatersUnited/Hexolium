package nucleus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/CheatersUnited/Hexolium/exchange"
)

const (
	requestTimeout     = 30 * time.Second
	maximumCatalogSize = 64 << 20
)

type Client struct {
	address   string
	cachePath string
	tag       string
	http      *http.Client
}

type cachedCatalog struct {
	Address string           `json:"address"`
	Tag     string           `json:"tag"`
	Catalog exchange.Catalog `json:"catalog"`
}

func New(address, cachePath string) (*Client, error) {
	checked, err := checkAddress(address)
	if err != nil {
		return nil, err
	}

	return &Client{
		address:   checked,
		cachePath: cachePath,
		http:      &http.Client{Timeout: requestTimeout},
	}, nil
}

func checkAddress(address string) (string, error) {
	parsed, err := url.Parse(address)
	if err != nil {
		return "", err
	}

	local := parsed.Hostname() == "127.0.0.1" || parsed.Hostname() == "localhost"
	if parsed.Host == "" || (parsed.Scheme != "https" && (parsed.Scheme != "http" || !local)) {
		return "", errors.New("the server address has to use https")
	}

	return strings.TrimSuffix(address, "/"), nil
}

func (client *Client) Cached() (exchange.Catalog, bool) {
	content, err := os.ReadFile(client.cachePath)
	if err != nil {
		return exchange.Catalog{}, false
	}

	var cached cachedCatalog
	if err := json.Unmarshal(content, &cached); err != nil || cached.Address != client.address {
		return exchange.Catalog{}, false
	}

	client.tag = cached.Tag
	return cached.Catalog, true
}

func (client *Client) Fetch(context context.Context) (exchange.Catalog, bool, error) {
	request, err := http.NewRequestWithContext(context, http.MethodGet, client.address+"/v1/catalog", nil)
	if err != nil {
		return exchange.Catalog{}, false, err
	}

	request.Header.Set("User-Agent", "Hexolium")
	if client.tag != "" {
		request.Header.Set("If-None-Match", client.tag)
	}

	response, err := client.http.Do(request)
	if err != nil {
		return exchange.Catalog{}, false, err
	}

	defer response.Body.Close()
	if response.StatusCode == http.StatusNotModified {
		return exchange.Catalog{}, false, nil
	}

	if response.StatusCode != http.StatusOK {
		return exchange.Catalog{}, false, fmt.Errorf("the server answered %s", response.Status)
	}

	var received exchange.Catalog
	if err := json.NewDecoder(io.LimitReader(response.Body, maximumCatalogSize)).Decode(&received); err != nil {
		return exchange.Catalog{}, false, fmt.Errorf("read catalog: %w", err)
	}

	client.tag = response.Header.Get("ETag")
	return received, true, client.save(received)
}

func (client *Client) save(received exchange.Catalog) error {
	content, err := json.Marshal(cachedCatalog{Address: client.address, Tag: client.tag, Catalog: received})
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(client.cachePath), 0o755); err != nil {
		return err
	}

	temporary := client.cachePath + ".new"
	if err := os.WriteFile(temporary, content, 0o644); err != nil {
		return err
	}

	return os.Rename(temporary, client.cachePath)
}
