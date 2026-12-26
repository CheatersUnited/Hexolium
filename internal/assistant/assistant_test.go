package assistant

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/CheatersUnited/Hexolium/internal/workshop"
)

type authorized struct{ token string }

func (transport authorized) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	request.Header.Set("Authorization", "Bearer "+transport.token)
	return http.DefaultTransport.RoundTrip(request)
}

func newService(t *testing.T) *Service {
	t.Helper()
	directory := t.TempDir()
	editor := workshop.New(workshop.Options{
		CheatDirectory:  filepath.Join(directory, "cheats"),
		RecordDirectory: filepath.Join(directory, "workshop"),
		Installed:       func(uint32) (workshop.Game, bool) { return workshop.Game{}, false },
		Programs:        func(string) []string { return []string{"Example.exe"} },
		Changed:         func(workshop.State) {},
		CheatsChanged:   func() {},
		Editing:         func(string) {},
	})
	service, err := New(filepath.Join(directory, "assistant.json"), "127.0.0.1:0", "1.0.0", editor)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { Stop(service) })
	return service
}

func call(t *testing.T, session *mcp.ClientSession, name string, arguments any) (string, bool) {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}

	content, err := json.Marshal(result.Content)
	if err != nil {
		t.Fatal(err)
	}

	return string(content), result.IsError
}

func TestAssistantCreatesCheats(t *testing.T) {
	service := newService(t)
	state, err := service.SetEnabled(true)
	if err != nil {
		t.Fatal(err)
	}

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   state.Address,
		HTTPClient: &http.Client{Transport: authorized{state.Token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	defer session.Close()
	if games, failed := call(t, session, "list_games", map[string]any{}); failed || !strings.Contains(games, "Example.exe") {
		t.Fatalf("unexpected games %s", games)
	}

	call(t, session, "open_game", map[string]any{"name": "Example", "executable": "Example.exe"})
	created, failed := call(t, session, "create_code_cheat", map[string]any{
		"name": "No damage", "signature": "29 41 10 5D C2", "offset": 0, "original": "29 41 10", "replacement": "90 90 90",
	})
	if failed || !strings.Contains(created, "no-damage") {
		t.Fatalf("unexpected cheat %s", created)
	}

	if edited, failed := call(t, session, "edit_cheat", map[string]any{"id": "no-damage", "category": "Player"}); failed || !strings.Contains(edited, "Player") {
		t.Fatalf("unexpected cheat %s", edited)
	}

	if problem, failed := call(t, session, "start_search", map[string]any{"comparison": "exact", "value": 5}); !failed || !strings.Contains(problem, "start the game first") {
		t.Fatalf("unexpected answer %s", problem)
	}

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, tool := range tools.Tools {
		if strings.Contains(tool.Name, "publish") || strings.Contains(tool.Name, "delete") {
			t.Fatalf("%s is reserved for the user", tool.Name)
		}
	}
}

func TestAccessNeedsTheKeyAndCanBeWithdrawn(t *testing.T) {
	service := newService(t)
	if state := service.State(); state.Enabled || state.Token != "" {
		t.Fatalf("the access is open by default: %+v", state)
	}

	first, err := service.SetEnabled(true)
	if err != nil {
		t.Fatal(err)
	}

	for _, authorization := range []string{"", "Bearer ", "Bearer wrong", first.Token} {
		request, err := http.NewRequest(http.MethodPost, first.Address, strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}

		request.Header.Set("Authorization", authorization)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}

		response.Body.Close()
		if response.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%q was answered with %d", authorization, response.StatusCode)
		}
	}

	if information, err := os.Stat(service.path); err != nil || information.Mode().Perm() != 0o600 {
		t.Fatalf("others can read the key: %v, %v", information, err)
	}

	if _, err := service.SetEnabled(false); err != nil {
		t.Fatal(err)
	}

	if _, err := http.Get(first.Address); err == nil {
		t.Fatal("the access is still open")
	}

	second, err := service.SetEnabled(true)
	if err != nil || second.Token == first.Token {
		t.Fatalf("the key was not renewed: %v", err)
	}

	Stop(service)
	reopened, err := New(service.path, service.listen, "1.0.0", service.editor)
	if err != nil {
		t.Fatal(err)
	}

	defer Stop(reopened)
	if err := Restore(reopened); err != nil || reopened.State().Token != second.Token {
		t.Fatalf("the access was not restored: %v", err)
	}
}
