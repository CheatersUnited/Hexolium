package main

import (
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/CheatersUnited/Hexolium/internal/settings"
	"github.com/CheatersUnited/Hexolium/internal/update"
)

const (
	updateEvent     = "update"
	downloadAddress = "https://github.com/CheatersUnited/Hexolium/releases/latest"
)

var (
	version       string
	updateKey     string
	updateAddress = downloadAddress + "/download/manifest.json"
)

func init() {
	application.RegisterEvent[update.State](updateEvent)
}

func newUpdates(app *application.App, store *settings.Store, executable string) *update.Service {
	options := update.Options{
		Version:       version,
		Replaceable:   update.Replaceable(executable),
		Automatic:     func() bool { return store.Preferences().Updates },
		OpenDownloads: func() error { return app.Browser.OpenURL(downloadAddress) },
		Changed:       func(state update.State) { app.Event.Emit(updateEvent, state) },
	}

	if version == "" || updateKey == "" {
		return update.New(options)
	}

	configuration, err := update.Configuration(version, updateAddress, updateKey)
	if err == nil {
		err = app.Updater.Init(configuration)
	}

	if err != nil {
		log.Println("Updates are not available:", err)
		return update.New(options)
	}

	options.Source = app.Updater
	return update.New(options)
}
