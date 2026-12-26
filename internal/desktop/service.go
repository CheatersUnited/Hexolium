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
	"time"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/donation"
	"github.com/CheatersUnited/Hexolium/internal/catalog"
	"github.com/CheatersUnited/Hexolium/internal/settings"
	"github.com/CheatersUnited/Hexolium/internal/steam"
	"github.com/CheatersUnited/Hexolium/internal/trainer"
)

const artworkPrefix = "/artwork/"

var errUnknownPack = errors.New("these cheats are no longer available")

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
	Creator     string `json:"creator"`
	Value       *Value `json:"value"`
}

type LeftOut struct {
	Name    string `json:"name"`
	Creator string `json:"creator"`
}

type Donation struct {
	Provider string `json:"provider"`
	Name     string `json:"name"`
}

type Pack struct {
	ID         string         `json:"id"`
	Origin     catalog.Origin `json:"origin"`
	CreatorID  string         `json:"creatorId"`
	Creator    string         `json:"creator"`
	Verified   bool           `json:"verified"`
	Favorite   bool           `json:"favorite"`
	CheatCount int            `json:"cheatCount"`
	UpdatedAt  *time.Time     `json:"updatedAt"`
	Donations  []Donation     `json:"donations"`
}

type Game struct {
	Key          string    `json:"key"`
	Name         string    `json:"name"`
	AppID        uint32    `json:"appId"`
	Executable   string    `json:"executable"`
	Installed    bool      `json:"installed"`
	OtherVersion bool      `json:"otherVersion"`
	Favorite     bool      `json:"favorite"`
	Artwork      []string  `json:"artwork"`
	Packs        []Pack    `json:"packs"`
	PackIDs      []string  `json:"packIds"`
	LeftOut      []LeftOut `json:"leftOut"`
	Hidden       int       `json:"hidden"`
	Cheats       []Cheat   `json:"cheats"`
}

type Service struct {
	settings     *settings.Store
	steamRoot    string
	trainer      *trainer.Trainer
	hotkeys      Hotkeys
	openURL      func(string) error
	report       func(string)
	gamesChanged func()
	mutex        sync.Mutex
	registered   string
	packsMutex   sync.Mutex
	local        []catalog.Pack
	bundled      []catalog.Pack
	editing      string
	online       []catalog.Pack
	waiting      *[]catalog.Pack
	versions     versions
	allowAccess  func() error
}

type Dependencies struct {
	Local        []catalog.Pack
	Bundled      []catalog.Pack
	Settings     *settings.Store
	SteamRoot    string
	Hotkeys      Hotkeys
	OpenURL      func(string) error
	Report       func(string)
	GamesChanged func()
	AllowAccess  func() error
}

func NewService(dependencies Dependencies) *Service {
	return &Service{
		local:        dependencies.Local,
		bundled:      dependencies.Bundled,
		settings:     dependencies.Settings,
		steamRoot:    dependencies.SteamRoot,
		hotkeys:      dependencies.Hotkeys,
		openURL:      dependencies.OpenURL,
		report:       dependencies.Report,
		gamesChanged: dependencies.GamesChanged,
		allowAccess:  dependencies.AllowAccess,
	}
}

func Connect(service *Service, trainer *trainer.Trainer) {
	service.trainer = trainer
}

func SessionChanged(service *Service, session trainer.Session) {
	service.applyHotkeys(session, false)
	if session.Phase == trainer.Idle {
		service.applyWaitingPacks()
	}
}

func SetOnlinePacks(service *Service, packs []catalog.Pack) {
	service.packsMutex.Lock()
	service.waiting = &packs
	service.packsMutex.Unlock()
	if service.trainer.Session().Phase == trainer.Idle {
		service.applyWaitingPacks()
	}
}

func SetLocalPacks(service *Service, packs []catalog.Pack) {
	service.packsMutex.Lock()
	service.local = packs
	service.packsMutex.Unlock()
	service.gamesChanged()
}

func SetEditing(service *Service, executable string) {
	service.packsMutex.Lock()
	changed := service.editing != executable
	service.editing = executable
	service.packsMutex.Unlock()
	if changed {
		service.trainer.Restart()
	}
}

func Definitions(service *Service) []definition.Definition {
	var definitions []definition.Definition
	service.packsMutex.Lock()
	editing := service.editing
	service.packsMutex.Unlock()
	for _, packs := range service.games() {
		if chosen := service.choose(packs).Definition(); !strings.EqualFold(chosen.Game.Executable, editing) {
			definitions = append(definitions, chosen)
		}
	}

	return definitions
}

func (service *Service) Games() []Game {
	var games []Game
	supported := map[uint32][]int{}
	favorites := service.settings.Choices().FavoriteGames
	hidden := service.hiddenPacks()
	for _, packs := range service.games() {
		chosen := service.choose(packs)
		game := chosen.Packs[0].Definition.Game
		key := strings.ToLower(game.Executable)
		supported[game.SteamAppID] = append(supported[game.SteamAppID], len(games))
		games = append(games, Game{
			Key:        key,
			Name:       game.Name,
			AppID:      game.SteamAppID,
			Executable: game.Executable,
			Installed:  game.SteamAppID == 0,
			Favorite:   slices.Contains(favorites, key),
			Artwork:    service.artwork(game.SteamAppID),
			Packs:      service.convertPacks(packs),
			PackIDs:    packIDs(chosen.Packs),
			LeftOut:    convertLeftOut(chosen),
			Hidden:     hidden[game.SteamAppID],
			Cheats:     service.cheats(chosen),
		})
	}

	if service.steamRoot != "" {
		for _, installed := range steam.Installed(service.steamRoot) {
			if indexes, ok := supported[installed.AppID]; ok {
				for _, index := range indexes {
					games[index].Installed = true
					games[index].OtherVersion = !service.versions.contains(installed, games[index].Executable)
				}

				continue
			}

			key := strconv.FormatUint(uint64(installed.AppID), 10)
			games = append(games, Game{
				Key:       key,
				Name:      installed.Name,
				AppID:     installed.AppID,
				Installed: true,
				Favorite:  slices.Contains(favorites, key),
				Artwork:   service.artwork(installed.AppID),
				Packs:     []Pack{},
				PackIDs:   []string{},
				LeftOut:   []LeftOut{},
				Hidden:    hidden[installed.AppID],
				Cheats:    []Cheat{},
			})
		}
	}

	games = withoutOtherVersions(games)
	slices.SortStableFunc(games, func(left, right Game) int {
		if (len(left.Cheats) > 0) != (len(right.Cheats) > 0) {
			return cmp.Compare(min(len(right.Cheats), 1), min(len(left.Cheats), 1))
		}

		return cmp.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name))
	})

	return games
}

func (service *Service) AllowAccess() error {
	err := service.allowAccess()
	service.trainer.Restart()
	return err
}

func (service *Service) Session() trainer.Session {
	return service.trainer.Session()
}

func (service *Service) Preferences() settings.Preferences {
	return service.settings.Preferences()
}

func (service *Service) SetPreferences(preferences settings.Preferences) error {
	return service.changeChoice(func() error { return service.settings.SetPreferences(preferences) })
}

func (service *Service) SelectPacks(executable string, packIDs []string) error {
	if len(packIDs) == 0 {
		return errUnknownPack
	}

	packs := catalog.ForGame(service.packs(), executable)
	for index, id := range packIDs {
		known := slices.ContainsFunc(packs, func(pack catalog.Pack) bool { return pack.ID == id })
		if !known || slices.Contains(packIDs[:index], id) {
			return errUnknownPack
		}
	}

	return service.changeChoice(func() error { return service.settings.SelectPacks(executable, packIDs[0], packIDs[1:]) })
}

func (service *Service) SetFavoriteCreator(creatorID string, favorite bool) error {
	return service.changeChoice(func() error { return service.settings.SetFavoriteCreator(creatorID, favorite) })
}

func (service *Service) SetFavoriteGame(key string, favorite bool) error {
	return service.settings.SetFavoriteGame(key, favorite)
}

func (service *Service) OpenDonation(packID, provider string) error {
	for _, pack := range service.packs() {
		if pack.ID != packID {
			continue
		}

		for _, link := range pack.Creator.Donations {
			if link.Provider != provider {
				continue
			}

			address, err := link.URL()
			if err != nil {
				return err
			}

			return service.openURL(address)
		}
	}

	return errUnknownPack
}

func (service *Service) Activate(id string) error {
	executable := service.trainer.Session().Executable
	if executable == "" {
		return trainer.ErrNotAttached
	}

	cheat, err := service.find(executable, id)
	if err != nil {
		return err
	}

	return service.trainer.Enable(id, service.settings.Cheat(executable, settingsKey(cheat)).Value)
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

	if err := service.settings.Update(executable, settingsKey(cheat), func(saved *settings.Cheat) { saved.Value = &number }); err != nil {
		return err
	}

	if service.trainer.Session().Executable == executable && service.trainer.IsActive(id) {
		return service.trainer.Enable(id, &number)
	}

	return nil
}

func (service *Service) SetHotkey(executable, id, hotkey string) error {
	chosen, err := service.find(executable, id)
	if err != nil {
		return err
	}

	for _, cheat := range service.chosen(executable).Cheats {
		key := settingsKey(cheat)
		if cheat.ID == id || hotkey == "" || service.settings.Cheat(executable, key).Hotkey != hotkey {
			continue
		}

		if err := service.settings.Update(executable, key, func(saved *settings.Cheat) { saved.Hotkey = "" }); err != nil {
			return err
		}
	}

	if err := service.settings.Update(executable, settingsKey(chosen), func(saved *settings.Cheat) { saved.Hotkey = hotkey }); err != nil {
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

func (service *Service) packs() []catalog.Pack {
	service.packsMutex.Lock()
	defer service.packsMutex.Unlock()
	return slices.Concat(service.local, service.bundled, catalog.Newest(service.online, service.settings.Preferences().Unverified))
}

func (service *Service) hiddenPacks() map[uint32]int {
	service.packsMutex.Lock()
	defer service.packsMutex.Unlock()
	hidden := map[uint32]int{}
	if service.settings.Preferences().Unverified {
		return hidden
	}

	visible := map[string]bool{}
	for _, pack := range catalog.Newest(service.online, false) {
		visible[pack.ID] = true
	}

	for _, pack := range catalog.Newest(service.online, true) {
		if !visible[pack.ID] && isPlayable(pack) {
			hidden[pack.Definition.Game.SteamAppID]++
		}
	}

	return hidden
}

func (service *Service) games() [][]catalog.Pack {
	all := service.packs()
	known := map[string]bool{}
	var games [][]catalog.Pack
	for _, pack := range all {
		executable := strings.ToLower(pack.Definition.Game.Executable)
		if !known[executable] && isPlayable(pack) {
			known[executable] = true
			games = append(games, catalog.ForGame(all, executable))
		}
	}

	return games
}

func (service *Service) choose(packs []catalog.Pack) catalog.Merge {
	choices := service.settings.Choices()
	executable := strings.ToLower(packs[0].Definition.Game.Executable)
	first := catalog.Choose(packs, catalog.Preference{PackID: choices.Packs[executable], FavoriteCreators: choices.FavoriteCreators})
	chosen := []catalog.Pack{first}
	for _, id := range choices.Merged[executable] {
		index := slices.IndexFunc(packs, func(pack catalog.Pack) bool { return pack.ID == id })
		if index >= 0 && id != first.ID {
			chosen = append(chosen, packs[index])
		}
	}

	return catalog.Combine(chosen)
}

func (service *Service) chosen(executable string) catalog.Merge {
	packs := catalog.ForGame(service.packs(), executable)
	if len(packs) == 0 {
		return catalog.Merge{}
	}

	return service.choose(packs)
}

func (service *Service) changeChoice(change func() error) error {
	executable := service.trainer.Session().Executable
	before := service.chosen(executable).Packs
	if err := change(); err != nil {
		return err
	}

	unchanged := slices.EqualFunc(before, service.chosen(executable).Packs, func(left, right catalog.Pack) bool {
		return left.ID == right.ID && left.Version == right.Version
	})
	if !unchanged {
		service.trainer.Restart()
	}

	return nil
}

func (service *Service) applyWaitingPacks() {
	service.packsMutex.Lock()
	waiting := service.waiting
	if waiting != nil {
		service.online = *waiting
		service.waiting = nil
	}

	service.packsMutex.Unlock()
	if waiting != nil {
		service.gamesChanged()
	}
}

func (service *Service) convertPacks(packs []catalog.Pack) []Pack {
	favorites := service.settings.Choices().FavoriteCreators
	converted := make([]Pack, 0, len(packs))
	for _, pack := range packs {
		donations := []Donation{}
		for _, link := range pack.Creator.Donations {
			provider, known := donation.Find(link.Provider)
			if _, err := link.URL(); known && err == nil {
				donations = append(donations, Donation{Provider: provider.ID, Name: provider.Name})
			}
		}

		converted = append(converted, Pack{
			ID:         pack.ID,
			Origin:     pack.Origin,
			CreatorID:  pack.Creator.ID,
			Creator:    pack.Creator.Name,
			Verified:   pack.Verified,
			Favorite:   slices.Contains(favorites, pack.Creator.ID),
			CheatCount: len(pack.Definition.Cheats),
			UpdatedAt:  pack.UpdatedAt,
			Donations:  donations,
		})
	}

	return converted
}

func packIDs(packs []catalog.Pack) []string {
	identifiers := make([]string, 0, len(packs))
	for _, pack := range packs {
		identifiers = append(identifiers, pack.ID)
	}

	return identifiers
}

func convertLeftOut(merge catalog.Merge) []LeftOut {
	converted := make([]LeftOut, 0, len(merge.LeftOut))
	for _, cheat := range merge.LeftOut {
		converted = append(converted, LeftOut{Name: cheat.Name, Creator: cheat.Pack.Creator.Name})
	}

	return converted
}

func settingsKey(cheat catalog.MergedCheat) string {
	if cheat.Pack.Origin == catalog.Online {
		return cheat.Pack.ID + "/" + cheat.SourceID
	}

	return cheat.SourceID
}

func (service *Service) hotkeysOf(executable string, merge catalog.Merge) map[string]string {
	assigned := map[string]string{}
	taken := map[string]bool{}
	for _, cheat := range merge.Cheats {
		hotkey := service.settings.Cheat(executable, settingsKey(cheat)).Hotkey
		if hotkey != "" && !taken[hotkey] {
			taken[hotkey] = true
			assigned[cheat.ID] = hotkey
		}
	}

	return assigned
}

func (service *Service) cheats(merge catalog.Merge) []Cheat {
	executable := merge.Packs[0].Definition.Game.Executable
	hotkeys := service.hotkeysOf(executable, merge)
	converted := make([]Cheat, 0, len(merge.Cheats))
	for _, cheat := range merge.Cheats {
		saved := service.settings.Cheat(executable, settingsKey(cheat))
		result := Cheat{
			ID:          cheat.ID,
			Name:        cheat.Name,
			Description: cheat.Description,
			Category:    cheat.Category,
			Hotkey:      hotkeys[cheat.ID],
			Creator:     cheat.Pack.Creator.Name,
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

func (service *Service) find(executable, id string) (catalog.MergedCheat, error) {
	for _, cheat := range service.chosen(executable).Cheats {
		if cheat.ID == id {
			return cheat, nil
		}
	}

	return catalog.MergedCheat{}, fmt.Errorf("unknown cheat %q", id)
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
	if executable == "" {
		return
	}

	for id, hotkey := range service.hotkeysOf(executable, service.chosen(executable)) {
		if err := service.hotkeys.Register(hotkey, func() { service.toggle(id) }); err != nil {
			service.report(fmt.Sprintf("Hotkey %s could not be set: %v", hotkey, err))
		}
	}
}
