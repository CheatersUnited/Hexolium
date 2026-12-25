package main

import (
	"context"
	"embed"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/CheatersUnited/Hexolium/cheats"
	"github.com/CheatersUnited/Hexolium/internal/catalog"
	"github.com/CheatersUnited/Hexolium/internal/client"
	"github.com/CheatersUnited/Hexolium/internal/desktop"
	"github.com/CheatersUnited/Hexolium/internal/launcher"
	"github.com/CheatersUnited/Hexolium/internal/settings"
	"github.com/CheatersUnited/Hexolium/internal/steam"
	"github.com/CheatersUnited/Hexolium/internal/trainer"
)

const (
	sessionEvent = "session"
	problemEvent = "problem"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	application.RegisterEvent[trainer.Session](sessionEvent)
	application.RegisterEvent[string](problemEvent)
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

	definitions, err := catalog.Load(cheats.Files, os.DirFS(filepath.Join(configuration, "cheats")))
	if err != nil {
		log.Println("Some cheat definitions were skipped:", err)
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
		Definitions: definitions,
		Settings:    store,
		SteamRoot:   steamRoot,
		Hotkeys:     desktop.GameHotkeys(app.GlobalShortcut),
		OpenURL:     app.Browser.OpenURL,
		Report:      func(problem string) { app.Event.Emit(problemEvent, problem) },
	})

	watcher := trainer.New(trainer.Options{
		Definitions: definitions,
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
		BackgroundColour: application.NewRGB(18, 38, 43),
		URL:              "/",
	})

	running, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	go func() { finished <- watcher.Run(running) }()
	runError := app.Run()
	cancel()
	if err := <-finished; err != nil {
		log.Println("The game connection was not closed cleanly:", err)
	}

	return runError
}
