package donation

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

type Provider struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Page string `json:"page"`
}

type Link struct {
	Provider string `json:"provider"`
	Handle   string `json:"handle"`
}

var providers = []Provider{
	{ID: "patreon", Name: "Patreon", Page: "patreon.com/"},
	{ID: "subscribestar", Name: "SubscribeStar", Page: "subscribestar.com/"},
	{ID: "buymeacoffee", Name: "Buy Me a Coffee", Page: "buymeacoffee.com/"},
	{ID: "github", Name: "GitHub Sponsors", Page: "github.com/sponsors/"},
	{ID: "paypal", Name: "PayPal", Page: "paypal.me/"},
	{ID: "kofi", Name: "Ko-fi", Page: "ko-fi.com/"},
	{ID: "liberapay", Name: "Liberapay", Page: "liberapay.com/"},
	{ID: "opencollective", Name: "Open Collective", Page: "opencollective.com/"},
}

var alternativePages = map[string][]string{
	"patreon": {"patreon.com/c/"},
	"paypal":  {"paypal.com/paypalme/"},
}

var handlePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

var (
	ErrUnknownProvider = errors.New("this donation provider is not supported")
	ErrInvalidHandle   = errors.New("this is not a valid name or link for the donation provider")
)

func Providers() []Provider {
	return slices.Clone(providers)
}

func Find(id string) (Provider, bool) {
	for _, provider := range providers {
		if provider.ID == id {
			return provider, true
		}
	}

	return Provider{}, false
}

func Parse(providerID, input string) (Link, error) {
	provider, ok := Find(providerID)
	if !ok {
		return Link{}, ErrUnknownProvider
	}

	handle := strings.TrimSpace(input)
	if strings.Contains(handle, "/") {
		extracted, err := provider.handleFromPage(handle)
		if err != nil {
			return Link{}, err
		}

		handle = extracted
	}

	handle = strings.TrimPrefix(handle, "@")
	if !handlePattern.MatchString(handle) {
		return Link{}, ErrInvalidHandle
	}

	return Link{Provider: provider.ID, Handle: handle}, nil
}

func (link Link) URL() (string, error) {
	provider, ok := Find(link.Provider)
	if !ok {
		return "", ErrUnknownProvider
	}

	if !handlePattern.MatchString(link.Handle) {
		return "", ErrInvalidHandle
	}

	return "https://" + provider.Page + link.Handle, nil
}

func (provider Provider) handleFromPage(address string) (string, error) {
	if !strings.Contains(address, "://") {
		address = "https://" + address
	}

	parsed, err := url.Parse(address)
	if err != nil || parsed.User != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return "", fmt.Errorf("%w %s", ErrInvalidHandle, provider.Name)
	}

	location := strings.TrimPrefix(strings.ToLower(parsed.Host), "www.") + strings.TrimSuffix(parsed.Path, "/")
	for _, page := range append(slices.Clone(alternativePages[provider.ID]), provider.Page) {
		if handle, ok := strings.CutPrefix(location, page); ok {
			return handle, nil
		}
	}

	return "", fmt.Errorf("%w %s", ErrInvalidHandle, provider.Name)
}
