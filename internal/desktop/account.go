package desktop

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/CheatersUnited/Hexolium/catalyst/definition"
	"github.com/CheatersUnited/Hexolium/donation"
	"github.com/CheatersUnited/Hexolium/internal/nucleus"
)

var errNoServer = errors.New("this version of Hexolium is not connected to a server")

var deviceNames = map[string]string{"windows": "Windows computer", "linux": "Linux computer"}

type AccountState struct {
	Available bool             `json:"available"`
	SignedIn  bool             `json:"signedIn"`
	Profile   *nucleus.Profile `json:"profile"`
}

type Publication struct {
	PackID      string    `json:"packId"`
	Game        string    `json:"game"`
	Executable  string    `json:"executable"`
	Number      int32     `json:"number"`
	Status      string    `json:"status"`
	Reason      string    `json:"reason"`
	CheatCount  int       `json:"cheatCount"`
	PublishedAt time.Time `json:"publishedAt"`
}

type AccountService struct {
	account    *nucleus.Account
	openURL    func(string) error
	definition func() (definition.Definition, error)
	published  func()
	mutex      sync.Mutex
	cancel     context.CancelFunc
}

type AccountDependencies struct {
	Account    *nucleus.Account
	OpenURL    func(string) error
	Definition func() (definition.Definition, error)
	Published  func()
}

func NewAccountService(dependencies AccountDependencies) *AccountService {
	return &AccountService{
		account:    dependencies.Account,
		openURL:    dependencies.OpenURL,
		definition: dependencies.Definition,
		published:  dependencies.Published,
	}
}

func (service *AccountService) State(context context.Context) (AccountState, error) {
	if service.account == nil {
		return AccountState{}, nil
	}

	state := AccountState{Available: true, SignedIn: service.account.SignedIn()}
	if !state.SignedIn {
		return state, nil
	}

	profile, err := service.account.Profile(context)
	if errors.Is(err, nucleus.ErrSignedOut) {
		return AccountState{Available: true}, nil
	}

	if err != nil {
		return state, err
	}

	state.Profile = &profile
	return state, nil
}

func (service *AccountService) Providers(context context.Context) ([]nucleus.Provider, error) {
	if service.account == nil {
		return nil, errNoServer
	}

	return service.account.Providers(context)
}

func (service *AccountService) DonationProviders() []donation.Provider {
	return donation.Providers()
}

func (service *AccountService) SignIn(parent context.Context, provider string) error {
	if service.account == nil {
		return errNoServer
	}

	service.CancelSignIn()
	running, cancel := context.WithCancel(parent)
	defer cancel()
	service.mutex.Lock()
	service.cancel = cancel
	service.mutex.Unlock()
	return service.account.SignIn(running, provider, cmp.Or(deviceNames[runtime.GOOS], "Computer"), service.openURL)
}

func (service *AccountService) CancelSignIn() {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if service.cancel != nil {
		service.cancel()
		service.cancel = nil
	}
}

func (service *AccountService) SignOut(context context.Context) error {
	return service.use(func(account *nucleus.Account) error { return account.SignOut(context) })
}

func (service *AccountService) Rename(context context.Context, name string) error {
	return service.use(func(account *nucleus.Account) error { return account.Rename(context, name) })
}

func (service *AccountService) Delete(context context.Context) error {
	return service.use(func(account *nucleus.Account) error { return account.Delete(context) })
}

func (service *AccountService) SetDonation(context context.Context, provider, handle string) error {
	return service.use(func(account *nucleus.Account) error { return account.SetDonation(context, provider, handle) })
}

func (service *AccountService) RemoveDonation(context context.Context, provider string) error {
	return service.use(func(account *nucleus.Account) error { return account.RemoveDonation(context, provider) })
}

func (service *AccountService) Devices(context context.Context) ([]nucleus.Device, error) {
	if service.account == nil {
		return nil, errNoServer
	}

	return service.account.Devices(context)
}

func (service *AccountService) EndDevice(context context.Context, id string) error {
	return service.use(func(account *nucleus.Account) error { return account.EndDevice(context, id) })
}

func (service *AccountService) Publications(context context.Context) ([]Publication, error) {
	if service.account == nil {
		return nil, errNoServer
	}

	versions, err := service.account.Versions(context)
	if err != nil {
		return nil, err
	}

	slices.SortStableFunc(versions, func(left, right nucleus.Version) int { return right.CreatedAt.Compare(left.CreatedAt) })
	publications := []Publication{}
	for _, version := range versions {
		if slices.ContainsFunc(publications, func(existing Publication) bool { return existing.PackID == version.PackID }) {
			continue
		}

		var content definition.Definition
		if err := json.Unmarshal(version.Definition, &content); err != nil {
			return nil, err
		}

		publications = append(publications, Publication{
			PackID:      version.PackID,
			Game:        content.Game.Name,
			Executable:  content.Game.Executable,
			Number:      version.Number,
			Status:      version.Status,
			Reason:      version.Reason,
			CheatCount:  len(content.Cheats),
			PublishedAt: version.CreatedAt,
		})
	}

	return publications, nil
}

func (service *AccountService) Publish(context context.Context, notes string) error {
	return service.use(func(account *nucleus.Account) error {
		content, err := service.definition()
		if err != nil {
			return err
		}

		if err := account.Publish(context, content, notes); err != nil {
			return err
		}

		service.published()
		return nil
	})
}

func (service *AccountService) Withdraw(context context.Context, packID string) error {
	return service.use(func(account *nucleus.Account) error {
		if err := account.Withdraw(context, packID); err != nil {
			return err
		}

		service.published()
		return nil
	})
}

func (service *AccountService) use(action func(*nucleus.Account) error) error {
	if service.account == nil {
		return errNoServer
	}

	return action(service.account)
}
