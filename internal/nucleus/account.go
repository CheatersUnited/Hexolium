package nucleus

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/donation"
)

const (
	loginTimeout        = 5 * time.Minute
	callbackTimeout     = 10 * time.Second
	accessMargin        = 30 * time.Second
	maximumResponseSize = 16 << 20
	callbackPath        = "/callback"
	secretSize          = 32
)

var (
	ErrSignedOut      = errors.New("you are signed out, please sign in again")
	ErrLoginCancelled = errors.New("the login was cancelled")
)

var loginProblems = map[string]string{
	"access_denied": "the login was cancelled in the browser",
	"banned":        "this account is locked",
	"login_failed":  "the login provider did not confirm the login, please try again",
}

type Provider struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Profile struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Publisher string          `json:"publisher"`
	Moderator bool            `json:"moderator"`
	Donations []donation.Link `json:"donations"`
}

type Device struct {
	ID         string    `json:"id"`
	Device     string    `json:"device"`
	Current    bool      `json:"current"`
	CreatedAt  time.Time `json:"createdAt"`
	LastUsedAt time.Time `json:"lastUsedAt"`
}

type Version struct {
	ID         string          `json:"id"`
	PackID     string          `json:"packId"`
	Number     int32           `json:"number"`
	Status     string          `json:"status"`
	Reason     string          `json:"reason"`
	Notes      string          `json:"notes"`
	Definition json.RawMessage `json:"definition"`
	CreatedAt  time.Time       `json:"createdAt"`
}

type Account struct {
	address string
	path    string
	http    *http.Client
	mutex   sync.Mutex
	access  string
	expires time.Time
}

type savedLogin struct {
	Address      string `json:"address"`
	RefreshToken string `json:"refreshToken"`
}

type tokens struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	ExpiresIn    int    `json:"expiresIn"`
}

type serverError struct {
	status  int
	Message string `json:"message"`
}

type loginAnswer struct {
	code    string
	problem error
}

func (failure *serverError) Error() string {
	if failure.Message == "" {
		return fmt.Sprintf("the server answered %d", failure.status)
	}

	return failure.Message
}

func NewAccount(address, path string) (*Account, error) {
	checked, err := checkAddress(address)
	if err != nil {
		return nil, err
	}

	return &Account{address: checked, path: path, http: &http.Client{Timeout: requestTimeout}}, nil
}

func (account *Account) SignedIn() bool {
	account.mutex.Lock()
	defer account.mutex.Unlock()
	_, ok := account.saved()
	return ok
}

func (account *Account) Providers(context context.Context) ([]Provider, error) {
	var providers []Provider
	err := account.send(context, http.MethodGet, "/v1/auth/providers", "", nil, &providers)
	return providers, err
}

func (account *Account) SignIn(parent context.Context, provider, device string, open func(string) error) error {
	limited, cancel := context.WithTimeout(parent, loginTimeout)
	defer cancel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("wait for the browser: %w", err)
	}

	state, verifier := secret(), secret()
	answers := make(chan loginAnswer, 1)
	server := &http.Server{Handler: callbackHandler(state, answers), ReadHeaderTimeout: callbackTimeout}
	go server.Serve(listener)
	defer func() {
		stopping, cancel := context.WithTimeout(context.Background(), callbackTimeout)
		defer cancel()
		server.Shutdown(stopping)
	}()

	challenge := sha256.Sum256([]byte(verifier))
	parameters := url.Values{
		"redirect":  {"http://" + listener.Addr().String() + callbackPath},
		"state":     {state},
		"challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])},
	}
	if err := open(account.address + "/v1/auth/" + url.PathEscape(provider) + "/start?" + parameters.Encode()); err != nil {
		return fmt.Errorf("open the browser: %w", err)
	}

	select {
	case <-limited.Done():
		return ErrLoginCancelled
	case answer := <-answers:
		if answer.problem != nil {
			return answer.problem
		}

		var received tokens
		body := map[string]string{"code": answer.code, "verifier": verifier, "device": device}
		if err := account.send(limited, http.MethodPost, "/v1/auth/token", "", body, &received); err != nil {
			return err
		}

		account.mutex.Lock()
		defer account.mutex.Unlock()
		return account.keep(received)
	}
}

func (account *Account) SignOut(context context.Context) error {
	err := account.call(context, http.MethodDelete, "/v1/me/sessions/current", nil, nil)
	if errors.Is(err, ErrSignedOut) {
		err = nil
	}

	account.mutex.Lock()
	defer account.mutex.Unlock()
	return errors.Join(err, account.forget())
}

func (account *Account) Profile(context context.Context) (Profile, error) {
	var profile Profile
	err := account.call(context, http.MethodGet, "/v1/me", nil, &profile)
	return profile, err
}

func (account *Account) Rename(context context.Context, name string) error {
	return account.call(context, http.MethodPatch, "/v1/me", map[string]string{"name": name}, nil)
}

func (account *Account) Delete(context context.Context) error {
	if err := account.call(context, http.MethodDelete, "/v1/me", nil, nil); err != nil {
		return err
	}

	account.mutex.Lock()
	defer account.mutex.Unlock()
	return account.forget()
}

func (account *Account) SetDonation(context context.Context, provider, handle string) error {
	link, err := donation.Parse(provider, handle)
	if err != nil {
		return err
	}

	return account.call(context, http.MethodPut, "/v1/me/donations/"+link.Provider, map[string]string{"handle": link.Handle}, nil)
}

func (account *Account) RemoveDonation(context context.Context, provider string) error {
	return account.call(context, http.MethodDelete, "/v1/me/donations/"+url.PathEscape(provider), nil, nil)
}

func (account *Account) Devices(context context.Context) ([]Device, error) {
	var devices []Device
	err := account.call(context, http.MethodGet, "/v1/me/sessions", nil, &devices)
	return devices, err
}

func (account *Account) EndDevice(context context.Context, id string) error {
	return account.call(context, http.MethodDelete, "/v1/me/sessions/"+url.PathEscape(id), nil, nil)
}

func (account *Account) Versions(context context.Context) ([]Version, error) {
	var versions []Version
	err := account.call(context, http.MethodGet, "/v1/me/packs", nil, &versions)
	return versions, err
}

func (account *Account) Publish(context context.Context, published definition.Definition, notes string) error {
	body := struct {
		Definition definition.Definition `json:"definition"`
		Notes      string                `json:"notes"`
	}{published, notes}
	return account.call(context, http.MethodPost, "/v1/me/packs", body, nil)
}

func (account *Account) Withdraw(context context.Context, packID string) error {
	return account.call(context, http.MethodDelete, "/v1/me/packs/"+url.PathEscape(packID), nil, nil)
}

func (account *Account) call(context context.Context, method, path string, body, result any) error {
	access, err := account.token(context, "")
	if err != nil {
		return err
	}

	err = account.send(context, method, path, access, body, result)
	if !isUnauthorized(err) {
		return err
	}

	if access, err = account.token(context, access); err != nil {
		return err
	}

	return account.send(context, method, path, access, body, result)
}

func (account *Account) token(context context.Context, refused string) (string, error) {
	account.mutex.Lock()
	defer account.mutex.Unlock()
	if account.access != "" && account.access != refused && time.Now().Before(account.expires) {
		return account.access, nil
	}

	saved, ok := account.saved()
	if !ok {
		return "", ErrSignedOut
	}

	var received tokens
	err := account.send(context, http.MethodPost, "/v1/auth/refresh", "", map[string]string{"refreshToken": saved.RefreshToken}, &received)
	if isUnauthorized(err) {
		return "", errors.Join(ErrSignedOut, account.forget())
	}

	if err != nil {
		return "", err
	}

	return received.AccessToken, account.keep(received)
}

func (account *Account) send(context context.Context, method, path, access string, body, result any) error {
	var content io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}

		content = bytes.NewReader(encoded)
	}

	request, err := http.NewRequestWithContext(context, method, account.address+path, content)
	if err != nil {
		return err
	}

	request.Header.Set("User-Agent", "Hexolium")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	if access != "" {
		request.Header.Set("Authorization", "Bearer "+access)
	}

	response, err := account.http.Do(request)
	if err != nil {
		return fmt.Errorf("the server could not be reached: %w", err)
	}

	defer response.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(response.Body, maximumResponseSize))
	if response.StatusCode >= http.StatusBadRequest {
		failure := &serverError{status: response.StatusCode}
		decoder.Decode(failure)
		return failure
	}

	if result == nil {
		return nil
	}

	return decoder.Decode(result)
}

func (account *Account) saved() (savedLogin, bool) {
	content, err := os.ReadFile(account.path)
	if err != nil {
		return savedLogin{}, false
	}

	var saved savedLogin
	err = json.Unmarshal(content, &saved)
	return saved, err == nil && saved.Address == account.address && saved.RefreshToken != ""
}

func (account *Account) keep(received tokens) error {
	account.access = received.AccessToken
	account.expires = time.Now().Add(time.Duration(received.ExpiresIn)*time.Second - accessMargin)
	content, err := json.Marshal(savedLogin{Address: account.address, RefreshToken: received.RefreshToken})
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(account.path), 0o755); err != nil {
		return err
	}

	temporary := account.path + ".new"
	if err := os.WriteFile(temporary, content, 0o600); err != nil {
		return err
	}

	return os.Rename(temporary, account.path)
}

func (account *Account) forget() error {
	account.access = ""
	if err := os.Remove(account.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	return nil
}

func callbackHandler(state string, answers chan<- loginAnswer) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		parameters := request.URL.Query()
		if request.URL.Path != callbackPath || parameters.Get("state") != state {
			http.NotFound(writer, request)
			return
		}

		answer := loginAnswer{code: parameters.Get("code")}
		title, text := "You are signed in", "You can close this page and return to Hexolium."
		if answer.code == "" {
			problem, known := loginProblems[parameters.Get("error")]
			if !known {
				problem = "the login failed, please try again"
			}

			answer.problem = errors.New(problem)
			title, text = "You are not signed in", "Return to Hexolium to try again."
		}

		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		writer.Header().Set("Referrer-Policy", "no-referrer")
		writer.Header().Set("Cache-Control", "no-store")
		fmt.Fprintf(writer, callbackPage, title, title, text)
		select {
		case answers <- answer:
		default:
		}
	})
}

const callbackPage = `<!doctype html><html lang="en"><meta charset="utf-8"><title>%s</title>
<style>body{display:grid;place-content:center;min-height:100vh;margin:0;background:#060809;color:#f1f7f6;font:17px sans-serif;text-align:center}
h1{margin:0;background:linear-gradient(100deg,#a4f600,#0df58a 48%%,#00e8ff);background-clip:text;color:transparent}</style>
<h1>%s</h1><p>%s</p></html>`

func isUnauthorized(err error) bool {
	var failure *serverError
	return errors.As(err, &failure) && failure.status == http.StatusUnauthorized
}

func secret() string {
	content := make([]byte, secretSize)
	rand.Read(content)
	return base64.RawURLEncoding.EncodeToString(content)
}
