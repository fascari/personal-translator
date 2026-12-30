package desktop

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/fascari/personal-translator/internal/settings"
)

const (
	updateChangedEvent  = "update:changed"
	updateCheckInterval = 24 * time.Hour
	updateCheckPoll     = time.Hour

	updateIdle       = "idle"
	updateChecking   = "checking"
	updateCurrent    = "current"
	updateAvailable  = "available"
	updateInstalling = "installing"

	updateCheckFailed   = "check_failed"
	updateInstallFailed = "install_failed"
)

var (
	_ updateInstaller            = (*updater.Updater)(nil)
	_ application.ServiceStartup = (*UpdatesService)(nil)
)

type (
	updateInstaller interface {
		Check(ctx context.Context) (*updater.Release, error)
		DownloadAndInstall(ctx context.Context) error
		DownloadedPath() string
		Restart(ctx context.Context) error
	}

	UpdateDTO struct {
		Status  string `json:"status"`
		Version string `json:"version"`
		Message string `json:"message"`
	}

	UpdatesOptions struct {
		Version     string
		Installer   func() updateInstaller
		Preferences settings.Store
		FocusWindow func()
		Now         func() time.Time
		Logger      *slog.Logger
		Changed     func()
	}

	UpdatesService struct {
		version     string
		installer   func() updateInstaller
		preferences settings.Store
		focusWindow func()
		now         func() time.Time
		logger      *slog.Logger
		changed     func()

		lifetime context.Context
		cancel   context.CancelFunc

		// Never held by Restart, because quitting waits for the main thread, where close waits for this lock.
		work sync.Mutex

		mu    sync.Mutex
		state UpdateDTO
	}
)

func NewUpdatesService(ctx context.Context, opts UpdatesOptions) *UpdatesService {
	lifetime, cancel := context.WithCancel(ctx)
	return &UpdatesService{
		version:     opts.Version,
		installer:   opts.Installer,
		preferences: opts.Preferences,
		focusWindow: opts.FocusWindow,
		now:         opts.Now,
		logger:      opts.Logger,
		changed:     opts.Changed,
		lifetime:    lifetime,
		cancel:      cancel,
		state:       UpdateDTO{Status: updateIdle},
	}
}

func (s *UpdatesService) ServiceStartup(context.Context, application.ServiceOptions) error {
	if s.version != "" {
		go s.checkPeriodically()
	}
	return nil
}

func (s *UpdatesService) State() UpdateDTO {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func (s *UpdatesService) Dismiss() {
	s.show(UpdateDTO{Status: updateIdle})
}

func (s *UpdatesService) Install() {
	version, ok := s.beginInstall()
	if !ok {
		return
	}
	s.changed()

	err := s.download()
	if err == nil {
		err = s.installer().Restart(s.lifetime)
	}
	if err == nil || s.lifetime.Err() != nil {
		return
	}
	s.logger.Error("install the update", "version", version, "error", err)
	s.mu.Lock()
	s.state = UpdateDTO{
		Status:  updateInstallFailed,
		Version: version,
		Message: fmt.Sprintf("Version %s could not be installed. Try again, or download it from GitHub.", version),
	}
	s.mu.Unlock()
	s.changed()
}

func (s *UpdatesService) checkNow() {
	s.focusWindow()
	if !s.show(UpdateDTO{Status: updateChecking}) {
		return
	}
	version, err := s.findNewer()
	switch {
	case s.lifetime.Err() != nil:
	case err != nil:
		s.logger.Error("check for updates", "error", err)
		s.show(UpdateDTO{
			Status:  updateCheckFailed,
			Message: "The app could not check for updates. Try again in a moment.",
		})
	case version == "":
		s.show(UpdateDTO{
			Status:  updateCurrent,
			Version: s.version,
		})
	default:
		s.show(UpdateDTO{
			Status:  updateAvailable,
			Version: version,
		})
	}
}

func (s *UpdatesService) checkPeriodically() {
	// Polls the wall clock, because a ticker of a day stops while the Mac sleeps.
	ticker := time.NewTicker(updateCheckPoll)
	defer ticker.Stop()
	var next time.Time
	for {
		if now := s.now().Round(0); !now.Before(next) {
			next = now.Add(updateCheckInterval)
			s.checkIfAllowed()
		}
		select {
		case <-s.lifetime.Done():
			return
		case <-ticker.C:
		}
	}
}

// checkIfAllowed shows only a newer version, because nobody asked for this check.
func (s *UpdatesService) checkIfAllowed() {
	isAllowed, err := s.isAllowed()
	if err != nil {
		s.logger.Error("read the update checks", "error", err)
		return
	}
	if !isAllowed {
		return
	}
	version, err := s.findNewer()
	if s.lifetime.Err() != nil {
		return
	}
	if err != nil {
		s.logger.Warn("check for updates", "error", err)
		return
	}
	if version != "" {
		s.show(UpdateDTO{
			Status:  updateAvailable,
			Version: version,
		})
	}
}

func (s *UpdatesService) isAllowed() (bool, error) {
	s.work.Lock()
	defer s.work.Unlock()
	if s.lifetime.Err() != nil {
		return false, nil
	}
	saved, err := s.preferences.Preferences(s.lifetime)
	if err != nil {
		return false, err
	}
	return !saved.SkipsUpdateChecks, nil
}

func (s *UpdatesService) findNewer() (string, error) {
	s.work.Lock()
	defer s.work.Unlock()
	if s.State().Status == updateInstalling {
		return "", nil
	}
	if err := s.lifetime.Err(); err != nil {
		return "", err
	}
	release, err := s.installer().Check(s.lifetime)
	if err != nil || release == nil {
		return "", err
	}
	return release.Version, nil
}

func (s *UpdatesService) download() error {
	s.work.Lock()
	defer s.work.Unlock()
	if err := s.lifetime.Err(); err != nil {
		return err
	}
	installer := s.installer()
	if err := installer.DownloadAndInstall(s.lifetime); err != nil {
		return err
	}
	// Wails unpacks to the end even after a quit, so nothing else would remove the folder beside the app.
	if err := s.lifetime.Err(); err != nil {
		return errors.Join(err, os.RemoveAll(filepath.Dir(installer.DownloadedPath())))
	}
	return nil
}

func (s *UpdatesService) beginInstall() (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	version := s.state.Version
	if s.state.Status != updateAvailable && s.state.Status != updateInstallFailed {
		return "", false
	}
	s.state = UpdateDTO{
		Status:  updateInstalling,
		Version: version,
	}
	return version, true
}

// show refuses to replace an installation in progress, because only Install knows how it ends.
func (s *UpdatesService) show(next UpdateDTO) bool {
	s.mu.Lock()
	isInstalling := s.state.Status == updateInstalling
	if !isInstalling {
		s.state = next
	}
	s.mu.Unlock()
	if isInstalling {
		return false
	}
	s.changed()
	return true
}

// close waits for a download to stop, because otherwise it would leave its folder beside the app.
func (s *UpdatesService) close() {
	s.cancel()
	s.work.Lock()
	defer s.work.Unlock()
}
