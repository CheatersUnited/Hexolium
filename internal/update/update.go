package update

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

type Phase string

const (
	Unavailable Phase = "unavailable"
	Idle        Phase = "idle"
	Checking    Phase = "checking"
	Current     Phase = "current"
	Available   Phase = "available"
	Downloading Phase = "downloading"
	Restarting  Phase = "restarting"
)

const (
	firstCheckDelay = 5 * time.Second
	checkInterval   = 6 * time.Hour
	checkTimeout    = 30 * time.Second
)

var errBusy = errors.New("an update is already in progress")

type State struct {
	Version   string `json:"version"`
	Phase     Phase  `json:"phase"`
	Available string `json:"available"`
	Manual    bool   `json:"manual"`
}

type Source interface {
	Check(context context.Context) (*updater.Release, error)
	DownloadAndInstall(context context.Context) error
	Restart(context context.Context) error
}

type Options struct {
	Source        Source
	Version       string
	Replaceable   bool
	Automatic     func() bool
	OpenDownloads func() error
	Changed       func(state State)
}

type Service struct {
	options Options
	mutex   sync.Mutex
	state   State
}

func New(options Options) *Service {
	phase := Idle
	if options.Source == nil {
		phase = Unavailable
	}

	return &Service{options: options, state: State{Version: options.Version, Phase: phase, Manual: !options.Replaceable}}
}

func Run(context context.Context, service *Service) {
	if service.options.Source == nil {
		return
	}

	timer := time.NewTimer(firstCheckDelay)
	defer timer.Stop()
	for {
		select {
		case <-context.Done():
			return
		case <-timer.C:
		}

		if service.options.Automatic() && service.State().Phase != Available {
			if err := service.Check(context); err != nil && !errors.Is(err, errBusy) {
				log.Println("Updates could not be checked:", err)
			}
		}

		timer.Reset(checkInterval)
	}
}

func (service *Service) State() State {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	return service.state
}

func (service *Service) Check(parent context.Context) error {
	previous, err := service.begin(Checking, Idle, Current, Available)
	if err != nil {
		return err
	}

	limited, cancel := context.WithTimeout(parent, checkTimeout)
	defer cancel()
	release, err := service.options.Source.Check(limited)
	switch {
	case err != nil:
		service.change(previous.Phase, previous.Available)
		return err
	case release == nil:
		service.change(Current, "")
	default:
		service.change(Available, release.Version)
	}

	return nil
}

func (service *Service) Install(context context.Context) error {
	if service.State().Manual {
		return service.options.OpenDownloads()
	}

	previous, err := service.begin(Downloading, Available)
	if err != nil {
		return err
	}

	if err := service.options.Source.DownloadAndInstall(context); err != nil {
		service.change(Available, previous.Available)
		return fmt.Errorf("the update was not installed, because it could not be downloaded or is not genuine. Hexolium stays unchanged (%w)", err)
	}

	service.change(Restarting, previous.Available)
	if err := service.options.Source.Restart(context); err != nil {
		service.change(Available, previous.Available)
		return err
	}

	return nil
}

func (service *Service) begin(next Phase, allowed ...Phase) (State, error) {
	service.mutex.Lock()
	previous := service.state
	for _, phase := range allowed {
		if previous.Phase == phase {
			service.state.Phase = next
			state := service.state
			service.mutex.Unlock()
			service.options.Changed(state)
			return previous, nil
		}
	}

	service.mutex.Unlock()
	if previous.Phase == Unavailable {
		return previous, errors.New("this version of Hexolium cannot check for updates")
	}

	return previous, errBusy
}

func (service *Service) change(phase Phase, available string) {
	service.mutex.Lock()
	service.state.Phase, service.state.Available = phase, available
	state := service.state
	service.mutex.Unlock()
	service.options.Changed(state)
}
