package nucleus

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

type accountServer struct {
	*httptest.Server
	challenge string
	refreshes int
	accepted  string
}

func newAccountServer(t *testing.T) *accountServer {
	t.Helper()
	server := &accountServer{}
	issue := func(writer http.ResponseWriter) {
		server.refreshes++
		server.accepted = "access-" + strconv.Itoa(server.refreshes)
		json.NewEncoder(writer).Encode(tokens{AccessToken: server.accepted, RefreshToken: "refresh-" + strconv.Itoa(server.refreshes), ExpiresIn: 900})
	}

	routes := http.NewServeMux()
	routes.HandleFunc("GET /v1/auth/github/start", func(writer http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		server.challenge = query.Get("challenge")
		answer := url.Values{"state": {query.Get("state")}, "code": {"code"}}
		http.Redirect(writer, request, query.Get("redirect")+"?"+answer.Encode(), http.StatusSeeOther)
	})
	routes.HandleFunc("GET /v1/auth/discord/start", func(writer http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		answer := url.Values{"state": {query.Get("state")}, "error": {"banned"}}
		http.Redirect(writer, request, query.Get("redirect")+"?"+answer.Encode(), http.StatusSeeOther)
	})
	routes.HandleFunc("POST /v1/auth/token", func(writer http.ResponseWriter, request *http.Request) {
		var body map[string]string
		json.NewDecoder(request.Body).Decode(&body)
		challenge := sha256.Sum256([]byte(body["verifier"]))
		if body["code"] != "code" || base64.RawURLEncoding.EncodeToString(challenge[:]) != server.challenge {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}

		issue(writer)
	})
	routes.HandleFunc("POST /v1/auth/refresh", func(writer http.ResponseWriter, request *http.Request) {
		var body map[string]string
		json.NewDecoder(request.Body).Decode(&body)
		if body["refreshToken"] != "refresh-"+strconv.Itoa(server.refreshes) {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}

		issue(writer)
	})
	routes.HandleFunc("GET /v1/me", func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer "+server.accepted {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}

		json.NewEncoder(writer).Encode(Profile{Name: "Creator"})
	})
	server.Server = httptest.NewServer(routes)
	t.Cleanup(server.Close)
	return server
}

func browse(address string) error {
	response, err := http.Get(address)
	if err != nil {
		return err
	}

	return response.Body.Close()
}

func TestAccountSignsInAndRefreshes(t *testing.T) {
	server := newAccountServer(t)
	path := filepath.Join(t.TempDir(), "login.json")
	account, err := NewAccount(server.URL, path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := account.Profile(t.Context()); !errors.Is(err, ErrSignedOut) || account.SignedIn() {
		t.Fatalf("expected to be signed out, got %v", err)
	}

	if err := account.SignIn(t.Context(), "github", "Computer", browse); err != nil {
		t.Fatal(err)
	}

	information, err := os.Stat(path)
	if err != nil || information.Mode().Perm() != 0o600 {
		t.Fatalf("the login is readable by others: %v, %v", information.Mode(), err)
	}

	reopened, _ := NewAccount(server.URL, path)
	if profile, err := reopened.Profile(t.Context()); err != nil || profile.Name != "Creator" {
		t.Fatalf("unexpected profile %+v, %v", profile, err)
	}

	server.accepted = "expired"
	if _, err := reopened.Profile(t.Context()); err != nil {
		t.Fatalf("a refused access token was not renewed: %v", err)
	}

	server.accepted = "expired"
	server.refreshes = 40
	if _, err := reopened.Profile(t.Context()); !errors.Is(err, ErrSignedOut) || reopened.SignedIn() {
		t.Fatalf("an ended session was kept: %v", err)
	}
}

func TestLoginBelongsToOneServer(t *testing.T) {
	server := newAccountServer(t)
	path := filepath.Join(t.TempDir(), "login.json")
	account, _ := NewAccount(server.URL, path)
	if err := account.SignIn(t.Context(), "github", "Computer", browse); err != nil {
		t.Fatal(err)
	}

	other, _ := NewAccount("https://other.example", path)
	if other.SignedIn() {
		t.Fatal("the login would be sent to another server")
	}
}

func TestSignInReportsProblems(t *testing.T) {
	server := newAccountServer(t)
	account, _ := NewAccount(server.URL, filepath.Join(t.TempDir(), "login.json"))
	if err := account.SignIn(t.Context(), "discord", "Computer", browse); err == nil || err.Error() != loginProblems["banned"] {
		t.Fatalf("unexpected problem %v", err)
	}

	cancelled, cancel := context.WithCancel(t.Context())
	err := account.SignIn(cancelled, "github", "Computer", func(address string) error {
		parsed, _ := url.Parse(address)
		response, err := http.Get(parsed.Query().Get("redirect") + "?state=forged&code=code")
		if err != nil || response.StatusCode != http.StatusNotFound {
			t.Errorf("a forged answer was accepted: %v, %v", response, err)
		}

		cancel()
		return nil
	})
	if !errors.Is(err, ErrLoginCancelled) {
		t.Fatalf("unexpected result %v", err)
	}
}
