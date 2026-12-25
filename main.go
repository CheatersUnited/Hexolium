package main

import (
	"context"
	"embed"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/cheats"
	"github.com/CheatersUnited/Hexolium/exchange"
	"github.com/CheatersUnited/Hexolium/internal/catalog"
	"github.com/CheatersUnited/Hexolium/internal/client"
	"github.com/CheatersUnited/Hexolium/internal/desktop"
	"github.com/CheatersUnited/Hexolium/internal/launcher"
	"github.com/CheatersUnited/Hexolium/internal/nucleus"
	"github.com/CheatersUnited/Hexolium/internal/settings"
	"github.com/CheatersUnited/Hexolium/internal/steam"
	"github.com/CheatersUnited/Hexolium/internal/trainer"
)

const (
	sessionEvent = "session"
	problemEvent = "problem"
	gamesEvent   = "games"

	catalogInterval = 30 * time.Minute
	addressVariable = "HEXOLIUM_SERVER"
)

var serverAddress string

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	application.RegisterEvent[trainer.Session](sessionEvent)
	application.RegisterEvent[string](problemEvent)
	application.RegisterEvent[application.Void](gamesEvent)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	configuration, err := os.UserConfigDir()
	if err != nil {
		return err
	}

	configuration = filepath.Join(configuration, "hexolium")
	store, err := settings.Open(filepath.Join(configuration, "settings.json"))
	if err != nil {
		return err
	}

	bundled, err := catalog.FromFiles(cheats.Files, catalog.Bundled)
	if err != nil {
		return err
	}

	local, err := catalog.FromFiles(os.DirFS(filepath.Join(configuration, "cheats")), catalog.Local)
	if err != nil {
		log.Println("Some of your own cheats were skipped:", err)
	}

	executable, err := os.Executable()
	if err != nil {
		return err
	}

	agent := filepath.Join(filepath.Dir(executable), "hexolium-agent.exe")
	steamRoot, _ := steam.Root()
	app := application.New(application.Options{
		Name:        "Hexolium",
		Description: "Free trainer for singleplayer games",
		Assets: application.AssetOptions{
			Handler:        application.AssetFileServerFS(assets),
			Middleware:     desktop.ArtworkMiddleware(steamRoot),
			DisableLogging: true,
		},
		Mac: application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})

	service := desktop.NewService(desktop.Dependencies{
		Packs:        append(local, bundled...),
		Settings:     store,
		SteamRoot:    steamRoot,
		Hotkeys:      desktop.GameHotkeys(app.GlobalShortcut),
		OpenURL:      app.Browser.OpenURL,
		Report:       func(problem string) { app.Event.Emit(problemEvent, problem) },
		GamesChanged: func() { app.Event.Emit(gamesEvent) },
	})

	watcher := trainer.New(trainer.Options{
		Definitions: func() []definition.Definition { return desktop.Definitions(service) },
		Running:     launcher.Running,
		Connect: func(executable string) (trainer.Connection, error) {
			command, err := launcher.Command(agent, executable)
			if err != nil {
				return nil, err
			}

			return client.Start(command)
		},
		Changed: func(session trainer.Session) {
			app.Event.Emit(sessionEvent, session)
			desktop.SessionChanged(service, session)
		},
	})

	desktop.Connect(service, watcher)
	app.RegisterService(application.NewService(service))
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Hexolium",
		Width:            1120,
		Height:           740,
		MinWidth:         820,
		MinHeight:        560,
		BackgroundColour: application.NewRGB(6, 8, 9),
		URL:              "/",
	})

	running, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	go func() { finished <- watcher.Run(running) }()
	go followCatalog(running, service)
	runError := app.Run()
	cancel()
	if err := <-finished; err != nil {
		log.Println("The game connection was not closed cleanly:", err)
	}

	return runError
}

func followCatalog(context context.Context, service *desktop.Service) {
	address := serverAddress
	if override := os.Getenv(addressVariable); override != "" {
		address = override
	}

	if address == "" {
		return
	}

	cache, err := os.UserCacheDir()
	if err != nil {
		log.Println("The online catalog is not available:", err)
		return
	}

	server, err := nucleus.New(address, filepath.Join(cache, "hexolium", "catalog.json"))
	if err != nil {
		log.Println("The online catalog is not available:", err)
		return
	}

	if cached, ok := server.Cached(); ok {
		applyCatalog(service, cached)
	}

	ticker := time.NewTicker(catalogInterval)
	defer ticker.Stop()
	for {
		received, changed, err := server.Fetch(context)
		if err != nil {
			log.Println("The online catalog could not be updated:", err)
		}

		if changed {
			applyCatalog(service, received)
		}

		select {
		case <-context.Done():
			return
		case <-ticker.C:
		}
	}
}

func applyCatalog(service *desktop.Service, received exchange.Catalog) {
	packs, err := catalog.FromExchange(received)
	if err != nil {
		log.Println("Some online cheats were skipped:", err)
	}

	desktop.SetOnlinePacks(service, packs)
}
