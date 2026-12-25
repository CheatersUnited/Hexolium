package desktop

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/internal/settings"
	"github.com/CheatersUnited/Hexolium/internal/steam"
	"github.com/CheatersUnited/Hexolium/internal/trainer"
)

const artworkPrefix = "/artwork/"

type Hotkeys interface {
	Register(accelerator string, callback func()) error
	UnregisterAll() error
}

type Value struct {
	Default float64  `json:"default"`
	Current float64  `json:"current"`
	Minimum *float64 `json:"minimum"`
	Maximum *float64 `json:"maximum"`
	Decimal bool     `json:"decimal"`
}

type Cheat struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Momentary   bool   `json:"momentary"`
	Hotkey      string `json:"hotkey"`
	Value       *Value `json:"value"`
}

type Game struct {
	Key        string   `json:"key"`
	Name       string   `json:"name"`
	AppID      uint32   `json:"appId"`
	Executable string   `json:"executable"`
	Installed  bool     `json:"installed"`
	Artwork    []string `json:"artwork"`
	Cheats     []Cheat  `json:"cheats"`
}

type Service struct {
	definitions []definition.Definition
	settings    *settings.Store
	steamRoot   string
	trainer     *trainer.Trainer
	hotkeys     Hotkeys
	openURL     func(string) error
	report      func(string)
	mutex       sync.Mutex
	registered  string
}

type Dependencies struct {
	Definitions []definition.Definition
	Settings    *settings.Store
	SteamRoot   string
	Hotkeys     Hotkeys
	OpenURL     func(string) error
	Report      func(string)
}

func NewService(dependencies Dependencies) *Service {
	return &Service{
		definitions: dependencies.Definitions,
		settings:    dependencies.Settings,
		steamRoot:   dependencies.SteamRoot,
		hotkeys:     dependencies.Hotkeys,
		openURL:     dependencies.OpenURL,
		report:      dependencies.Report,
	}
}

func Connect(service *Service, trainer *trainer.Trainer) {
	service.trainer = trainer
}

func SessionChanged(service *Service, session trainer.Session) {
	service.applyHotkeys(session, false)
}

func (service *Service) Games() []Game {
	var games []Game
	supported := map[uint32]int{}
	for _, entry := range service.definitions {
		supported[entry.Game.SteamAppID] = len(games)
		games = append(games, Game{
			Key:        entry.Game.Executable,
			Name:       entry.Game.Name,
			AppID:      entry.Game.SteamAppID,
			Executable: entry.Game.Executable,
			Artwork:    service.artwork(entry.Game.SteamAppID),
			Cheats:     service.cheats(entry),
		})
	}

	if service.steamRoot != "" {
		for _, installed := range steam.Installed(service.steamRoot) {
			if index, ok := supported[installed.AppID]; ok {
				games[index].Installed = true
				continue
			}

			games = append(games, Game{
				Key:       strconv.FormatUint(uint64(installed.AppID), 10),
				Name:      installed.Name,
				AppID:     installed.AppID,
				Installed: true,
				Artwork:   service.artwork(installed.AppID),
				Cheats:    []Cheat{},
			})
		}
	}

	slices.SortStableFunc(games, func(left, right Game) int {
		if (len(left.Cheats) > 0) != (len(right.Cheats) > 0) {
			return cmp.Compare(len(right.Cheats), len(left.Cheats))
		}

		return cmp.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name))
	})

	return games
}

func (service *Service) Session() trainer.Session {
	return service.trainer.Session()
}

func (service *Service) Preferences() settings.Preferences {
	return service.settings.Preferences()
}

func (service *Service) SetPreferences(preferences settings.Preferences) error {
	return service.settings.SetPreferences(preferences)
}

func (service *Service) Activate(id string) error {
	return service.trainer.Enable(id, service.settings.Cheat(service.trainer.Session().Executable, id).Value)
}

func (service *Service) Deactivate(id string) error {
	return service.trainer.Disable(id)
}

func (service *Service) SetValue(executable, id string, number float64) error {
	cheat, err := service.find(executable, id)
	if err != nil {
		return err
	}

	if cheat.Value == nil {
		return errors.New("this cheat does not take a value")
	}

	if _, err := cheat.Value.Encode(number); err != nil {
		return err
	}

	if err := service.settings.Update(executable, id, func(saved *settings.Cheat) { saved.Value = &number }); err != nil {
		return err
	}

	if service.trainer.Session().Executable == executable && service.trainer.IsActive(id) {
		return service.trainer.Enable(id, &number)
	}

	return nil
}

func (service *Service) SetHotkey(executable, id, hotkey string) error {
	if _, err := service.find(executable, id); err != nil {
		return err
	}

	for _, entry := range service.definitions {
		if entry.Game.Executable != executable {
			continue
		}

		for _, cheat := range entry.Cheats {
			saved := service.settings.Cheat(executable, cheat.ID).Hotkey
			if cheat.ID == id || hotkey == "" || saved != hotkey {
				continue
			}

			if err := service.settings.Update(executable, cheat.ID, func(saved *settings.Cheat) { saved.Hotkey = "" }); err != nil {
				return err
			}
		}
	}

	if err := service.settings.Update(executable, id, func(saved *settings.Cheat) { saved.Hotkey = hotkey }); err != nil {
		return err
	}

	service.applyHotkeys(service.trainer.Session(), true)
	return nil
}

func (service *Service) Launch(appID uint32) error {
	if appID == 0 {
		return errors.New("this game cannot be started through Steam")
	}

	return service.openURL(fmt.Sprintf("steam://rungameid/%d", appID))
}

func ArtworkMiddleware(steamRoot string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			remainder, ok := strings.CutPrefix(request.URL.Path, artworkPrefix)
			if !ok {
				next.ServeHTTP(writer, request)
				return
			}

			identifier, kind, _ := strings.Cut(remainder, "/")
			appID, err := strconv.ParseUint(identifier, 10, 32)
			artwork, known := artworkKinds[kind]
			if err != nil || !known {
				http.NotFound(writer, request)
				return
			}

			path, ok := steam.ArtworkPath(steamRoot, uint32(appID), artwork)
			if !ok {
				http.NotFound(writer, request)
				return
			}

			http.ServeFile(writer, request, path)
		})
	}
}

var artworkKinds = map[string]steam.Artwork{"cover": steam.Cover, "hero": steam.Hero}

func (service *Service) artwork(appID uint32) []string {
	available := []string{}
	for kind, artwork := range artworkKinds {
		if _, ok := steam.ArtworkPath(service.steamRoot, appID, artwork); ok {
			available = append(available, kind)
		}
	}

	slices.Sort(available)
	return available
}

func (service *Service) cheats(entry definition.Definition) []Cheat {
	converted := make([]Cheat, 0, len(entry.Cheats))
	for _, cheat := range entry.Cheats {
		saved := service.settings.Cheat(entry.Game.Executable, cheat.ID)
		result := Cheat{
			ID:          cheat.ID,
			Name:        cheat.Name,
			Description: cheat.Description,
			Category:    cheat.Category,
			Hotkey:      saved.Hotkey,
		}

		if value := cheat.Value; value != nil {
			result.Momentary = value.Mode == definition.Set
			result.Value = &Value{
				Default: value.Default,
				Current: value.Default,
				Minimum: value.Minimum,
				Maximum: value.Maximum,
				Decimal: value.Type == definition.Float32 || value.Type == definition.Float64,
			}

			if saved.Value != nil {
				result.Value.Current = *saved.Value
			}
		}

		converted = append(converted, result)
	}

	return converted
}

func (service *Service) find(executable, id string) (definition.Cheat, error) {
	for _, entry := range service.definitions {
		if entry.Game.Executable != executable {
			continue
		}

		for _, cheat := range entry.Cheats {
			if cheat.ID == id {
				return cheat, nil
			}
		}
	}

	return definition.Cheat{}, fmt.Errorf("unknown cheat %q", id)
}

func (service *Service) toggle(id string) {
	action := service.Activate
	if service.trainer.IsActive(id) {
		action = service.Deactivate
	}

	if err := action(id); err != nil {
		service.report(err.Error())
	}
}

func (service *Service) applyHotkeys(session trainer.Session, force bool) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	executable := ""
	if session.Phase == trainer.Connected {
		executable = session.Executable
	}

	if service.registered == executable && !force {
		return
	}

	if service.registered != "" {
		if err := service.hotkeys.UnregisterAll(); err != nil {
			service.report(fmt.Sprintf("Hotkeys could not be released: %v", err))
		}
	}

	service.registered = executable
	for _, entry := range service.definitions {
		if executable == "" || entry.Game.Executable != executable {
			continue
		}

		for _, cheat := range entry.Cheats {
			hotkey := service.settings.Cheat(executable, cheat.ID).Hotkey
			if hotkey == "" {
				continue
			}

			if err := service.hotkeys.Register(hotkey, func() { service.toggle(cheat.ID) }); err != nil {
				service.report(fmt.Sprintf("Hotkey %s could not be set: %v", hotkey, err))
			}
		}
	}
}
