package assistant

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/CheatersUnited/Hexolium/internal/workshop"
)

const (
	DefaultAddress = "127.0.0.1:47920"
	endpoint       = "/mcp"
	headerTimeout  = 10 * time.Second
	sessionTimeout = time.Hour
)

type State struct {
	Enabled bool   `json:"enabled"`
	Address string `json:"address"`
	Token   string `json:"token"`
}

type Service struct {
	mutex   sync.Mutex
	path    string
	listen  string
	version string
	editor  *workshop.Workshop
	saved   saved
	server  *http.Server
	address string
}

type saved struct {
	Enabled bool   `json:"enabled"`
	Token   string `json:"token"`
}

func New(path, listen, version string, editor *workshop.Workshop) (*Service, error) {
	service := &Service{path: path, listen: listen, version: version, editor: editor}
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return service, nil
	}

	if err == nil {
		err = json.Unmarshal(content, &service.saved)
	}

	if err != nil {
		return nil, fmt.Errorf("read assistant settings %s: %w", path, err)
	}

	return service, nil
}

func Restore(service *Service) error {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if !service.saved.Enabled {
		return nil
	}

	return service.start()
}

func Stop(service *Service) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	service.stop()
}

func (service *Service) State() State {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if service.server == nil {
		return State{}
	}

	return State{Enabled: true, Address: "http://" + service.address + endpoint, Token: service.saved.Token}
}

func (service *Service) SetEnabled(enabled bool) (State, error) {
	if err := service.setEnabled(enabled); err != nil {
		return State{}, err
	}

	return service.State(), nil
}

func (service *Service) setEnabled(enabled bool) error {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if enabled {
		if service.saved.Token == "" {
			service.saved.Token = rand.Text()
		}

		if err := service.start(); err != nil {
			return err
		}
	} else {
		service.stop()
		service.saved.Token = ""
	}

	service.saved.Enabled = enabled
	return service.save()
}

func (service *Service) start() error {
	if service.server != nil {
		return nil
	}

	if service.saved.Token == "" {
		return errors.New("the access key for assistants is missing. Switch the access off and on again")
	}

	listener, err := net.Listen("tcp", service.listen)
	if err != nil {
		return fmt.Errorf("the access for assistants could not be opened: %w", err)
	}

	tools := newServer(service.editor, service.version)
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return tools }, &mcp.StreamableHTTPOptions{SessionTimeout: sessionTimeout})
	routes := http.NewServeMux()
	routes.Handle(endpoint, protect(service.saved.Token, handler))
	server := &http.Server{Handler: routes, ReadHeaderTimeout: headerTimeout}
	service.server = server
	service.address = listener.Addr().String()
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			log.Println("The access for assistants was closed:", err)
		}
	}()
	return nil
}

func (service *Service) stop() {
	if service.server != nil {
		service.server.Close()
		service.server = nil
	}
}

func (service *Service) save() error {
	content, err := json.MarshalIndent(service.saved, "", "  ")
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(service.path), 0o755); err != nil {
		return err
	}

	return os.WriteFile(service.path, content, 0o600)
}

func protect(token string, next http.Handler) http.Handler {
	expected := []byte("Bearer " + token)
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if subtle.ConstantTimeCompare([]byte(request.Header.Get("Authorization")), expected) != 1 {
			http.Error(writer, "the access key is missing or wrong", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(writer, request)
	})
}
