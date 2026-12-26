package update

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

type fakeSource struct {
	release       *updater.Release
	checkError    error
	downloadError error
	restarted     bool
}

func (source *fakeSource) Check(context.Context) (*updater.Release, error) {
	return source.release, source.checkError
}

func (source *fakeSource) DownloadAndInstall(context.Context) error {
	return source.downloadError
}

func (source *fakeSource) Restart(context.Context) error {
	source.restarted = true
	return nil
}

func newService(source Source, replaceable bool, phases *[]Phase, opened *bool) *Service {
	return New(Options{
		Source:        source,
		Version:       "1.0.0",
		Replaceable:   replaceable,
		OpenDownloads: func() error { *opened = true; return nil },
		Changed:       func(state State) { *phases = append(*phases, state.Phase) },
	})
}

func TestInstallDownloadsAndRestarts(t *testing.T) {
	var phases []Phase
	var opened bool
	source := &fakeSource{release: &updater.Release{Version: "1.1.0"}, downloadError: errors.New("offline")}
	service := newService(source, true, &phases, &opened)
	if err := service.Install(t.Context()); err == nil {
		t.Fatal("installed without a known update")
	}

	if err := service.Check(t.Context()); err != nil {
		t.Fatal(err)
	}

	if err := service.Install(t.Context()); err == nil || service.State().Phase != Available || service.State().Available != "1.1.0" {
		t.Fatalf("a failed download was not offered again: %v, %+v", err, service.State())
	}

	source.downloadError = nil
	if err := service.Install(t.Context()); err != nil || !source.restarted || opened {
		t.Fatalf("not restarted: %v", err)
	}

	if expected := []Phase{Checking, Available, Downloading, Available, Downloading, Restarting}; !slices.Equal(phases, expected) {
		t.Fatalf("unexpected phases %v", phases)
	}
}

func TestPackagesOpenTheDownloads(t *testing.T) {
	var phases []Phase
	var opened bool
	source := &fakeSource{release: &updater.Release{Version: "1.1.0"}}
	service := newService(source, false, &phases, &opened)
	if err := errors.Join(service.Check(t.Context()), service.Install(t.Context())); err != nil {
		t.Fatal(err)
	}

	if !opened || source.restarted || service.State().Phase != Available {
		t.Fatalf("unexpected state %+v", service.State())
	}
}

func TestCheckKeepsKnownUpdateAfterFailure(t *testing.T) {
	var phases []Phase
	var opened bool
	source := &fakeSource{release: &updater.Release{Version: "1.1.0"}}
	service := newService(source, true, &phases, &opened)
	if err := service.Check(t.Context()); err != nil {
		t.Fatal(err)
	}

	source.checkError = errors.New("offline")
	if err := service.Check(t.Context()); err == nil || service.State().Available != "1.1.0" {
		t.Fatalf("unexpected state %+v", service.State())
	}

	source.release, source.checkError = nil, nil
	if err := service.Check(t.Context()); err != nil || service.State().Phase != Current {
		t.Fatalf("unexpected state %+v", service.State())
	}
}

func TestServiceWithoutSource(t *testing.T) {
	service := New(Options{Changed: func(State) {}})
	if err := service.Check(t.Context()); err == nil || service.State().Phase != Unavailable {
		t.Fatalf("unexpected state %+v", service.State())
	}
}
