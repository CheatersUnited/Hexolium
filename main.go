package main

import (
	"cmp"
	"context"
	"embed"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	artwork "github.com/CheatersUnited/Hexolium/assets"
	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/cheats"
	"github.com/CheatersUnited/Hexolium/exchange"
	"github.com/CheatersUnited/Hexolium/internal/assistant"
	"github.com/CheatersUnited/Hexolium/internal/catalog"
	"github.com/CheatersUnited/Hexolium/internal/client"
	"github.com/CheatersUnited/Hexolium/internal/companion"
	"github.com/CheatersUnited/Hexolium/internal/desktop"
	"github.com/CheatersUnited/Hexolium/internal/launcher"
	"github.com/CheatersUnited/Hexolium/internal/menu"
	"github.com/CheatersUnited/Hexolium/internal/native"
	"github.com/CheatersUnited/Hexolium/internal/nucleus"
	"github.com/CheatersUnited/Hexolium/internal/settings"
	"github.com/CheatersUnited/Hexolium/internal/steam"
	"github.com/CheatersUnited/Hexolium/internal/trainer"
	"github.com/CheatersUnited/Hexolium/internal/update"
	"github.com/CheatersUnited/Hexolium/internal/workshop"
)

const (
	sessionEvent  = "session"
	problemEvent  = "problem"
	gamesEvent    = "games"
	workshopEvent = "workshop"

	catalogInterval = 30 * time.Minute
	addressVariable = "HEXOLIUM_SERVER"
)

var serverAddress string

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	application.RegisterEvent[trainer.Session](sessionEvent)
	application.RegisterEvent[string](problemEvent)
	application.RegisterEvent[workshop.State](workshopEvent)
	application.RegisterEvent[application.Void](gamesEvent)
}

func main() {
	start := run
	if companion.Requested() {
		start = companion.Serve
	}

	if err := start(); err != nil {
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

	cheatDirectory := filepath.Join(configuration, "cheats")

	executable, err := os.Executable()
	if err != nil {
		return err
	}

	if err := menu.Install(executable, artwork.Icon); err != nil {
		log.Println("The menu entry could not be created:", err)
	}

	agent, err := companion.Locate(executable)
	if err != nil {
		return err
	}

	steamRoot, _ := steam.Root()
	app := application.New(application.Options{
		Name:        "Hexolium",
		Description: "Free trainer for singleplayer games",
		Assets: application.AssetOptions{
			Handler:        application.AssetFileServerFS(assets),
			Middleware:     desktop.ArtworkMiddleware(steamRoot),
			DisableLogging: true,
		},
		Icon:  artwork.Icon,
		Linux: application.LinuxOptions{ApplicationID: menu.Identifier},
		Mac:   application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})

	service := desktop.NewService(desktop.Dependencies{
		Local:        loadLocalPacks(cheatDirectory),
		Bundled:      bundled,
		Settings:     store,
		SteamRoot:    steamRoot,
		Hotkeys:      desktop.GameHotkeys(app.GlobalShortcut),
		OpenURL:      app.Browser.OpenURL,
		Report:       func(problem string) { app.Event.Emit(problemEvent, problem) },
		GamesChanged: func() { app.Event.Emit(gamesEvent) },
		AllowAccess:  func() error { return native.Allow(agent.Native) },
	})

	watcher := trainer.New(trainer.Options{
		Definitions: func() []definition.Definition { return desktop.Definitions(service) },
		Running:     launcher.Running,
		Connect: func(executable string) (trainer.Connection, error) {
			return connect(agent, executable)
		},
		Changed: func(session trainer.Session) {
			app.Event.Emit(sessionEvent, session)
			desktop.SessionChanged(service, session)
		},
	})

	desktop.Connect(service, watcher)
	account := openAccount(filepath.Join(configuration, "login.json"))
	refreshCatalog := make(chan struct{}, 1)
	editor := workshop.New(workshop.Options{
		CheatDirectory:  cheatDirectory,
		RecordDirectory: filepath.Join(configuration, "workshop"),
		Installed:       func(appID uint32) (workshop.Game, bool) { return findInstalled(steamRoot, appID) },
		Programs:        launcher.Programs,
		Connect: func(executable string) (workshop.Connection, error) {
			return connect(agent, executable)
		},
		Changed:       func(state workshop.State) { app.Event.Emit(workshopEvent, state) },
		CheatsChanged: func() { desktop.SetLocalPacks(service, loadLocalPacks(cheatDirectory)) },
		Editing:       func(executable string) { desktop.SetEditing(service, executable) },
		ChooseTable: func() (string, error) {
			return app.Dialog.OpenFile().SetTitle("Open a Cheat Engine table").
				AddFilter("Cheat Engine tables", "*.CT;*.ct").PromptForSingleSelection()
		},
	})
	app.RegisterService(application.NewService(service))
	app.RegisterService(application.NewService(editor))
	app.RegisterService(application.NewService(desktop.NewAccountService(desktop.AccountDependencies{
		Account:    account,
		OpenURL:    app.Browser.OpenURL,
		Definition: func() (definition.Definition, error) { return workshop.Definition(editor) },
		Published: func() {
			select {
			case refreshCatalog <- struct{}{}:
			default:
			}
		},
	})))
	helper, err := assistant.New(filepath.Join(configuration, "assistant.json"), assistant.DefaultAddress, cmp.Or(version, "development"), editor)
	if err != nil {
		return err
	}

	if err := assistant.Restore(helper); err != nil {
		log.Println(err)
	}

	defer assistant.Stop(helper)
	app.RegisterService(application.NewService(helper))
	updates := newUpdates(app, store, executable)
	app.RegisterService(application.NewService(updates))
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
	finished := make(chan error, 2)
	go func() { finished <- watcher.Run(running) }()
	go func() { finished <- workshop.Run(running, editor) }()
	go followCatalog(running, service, refreshCatalog)
	go update.Run(running, updates)
	runError := app.Run()
	cancel()
	for range cap(finished) {
		if err := <-finished; err != nil {
			log.Println("The game connection was not closed cleanly:", err)
		}
	}

	return runError
}

func connect(agent companion.Agent, executable string) (*client.Client, error) {
	if definition.IsLinuxProgram(executable) {
		command, err := native.Command(agent.Native)
		if err != nil {
			return nil, err
		}

		return client.Start(command)
	}

	command, err := launcher.Command(agent.Path, executable)
	if err != nil {
		return nil, err
	}

	return client.Start(agent.Apply(command))
}

func loadLocalPacks(directory string) []catalog.Pack {
	packs, err := catalog.FromFiles(os.DirFS(directory), catalog.Local)
	if err != nil {
		log.Println("Some of your own cheats were skipped:", err)
	}

	return packs
}

func findInstalled(steamRoot string, appID uint32) (workshop.Game, bool) {
	if steamRoot == "" || appID == 0 {
		return workshop.Game{}, false
	}

	for _, installed := range steam.Installed(steamRoot) {
		if installed.AppID == appID {
			return workshop.Game{Name: installed.Name, AppID: appID, Directory: filepath.Base(installed.Directory), Build: installed.Build}, true
		}
	}

	return workshop.Game{}, false
}

func server() string {
	return cmp.Or(os.Getenv(addressVariable), serverAddress)
}

func openAccount(path string) *nucleus.Account {
	if server() == "" {
		return nil
	}

	account, err := nucleus.NewAccount(server(), path)
	if err != nil {
		log.Println("Accounts are not available:", err)
		return nil
	}

	return account
}

func followCatalog(context context.Context, service *desktop.Service, refresh <-chan struct{}) {
	address := server()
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
		case <-refresh:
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
