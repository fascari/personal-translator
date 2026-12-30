package desktop

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/fascari/personal-translator/internal/history"
	"github.com/fascari/personal-translator/internal/ollama"
	"github.com/fascari/personal-translator/internal/settings"
)

const (
	historyNotAsked = "not_asked"
)

type (
	SettingsDTO struct {
		DisplayName   string `json:"displayName"`
		OllamaAddress string `json:"ollamaAddress"`
		OllamaIsLocal bool   `json:"ollamaIsLocal"`

		History          string `json:"history"`
		HistoryRetention string `json:"historyRetention"`

		ChecksForUpdates bool `json:"checksForUpdates"`
	}

	SettingsOptions struct {
		Preferences settings.Store
		Ollama      ollamaAccess
		DefaultName string
		OpenWindow  func()
		Logger      *slog.Logger
		Changed     func()
	}

	SettingsService struct {
		preferences settings.Store
		ollama      ollamaAccess
		defaultName string
		openWindow  func()
		logger      *slog.Logger
		changed     func()
	}
)

func NewSettingsService(opts SettingsOptions) *SettingsService {
	return &SettingsService{
		preferences: opts.Preferences,
		ollama:      opts.Ollama,
		defaultName: opts.DefaultName,
		openWindow:  opts.OpenWindow,
		logger:      opts.Logger,
		changed:     opts.Changed,
	}
}

func (s *SettingsService) Open() {
	s.openWindow()
}

func (s *SettingsService) Load(ctx context.Context) (SettingsDTO, error) {
	preferences, err := s.preferences.Preferences(ctx)
	if err != nil {
		s.logger.Error("read the settings", "error", err)
		return SettingsDTO{}, userMessage("The settings could not be read.")
	}
	host, err := s.ollama.host(ctx)
	if err != nil && !errors.Is(err, ollama.ErrInvalidHost) {
		s.logger.Error("read the ollama address", "error", err)
		return SettingsDTO{}, userMessage("The settings could not be read.")
	}
	return SettingsDTO{
		DisplayName:   cmp.Or(preferences.DisplayName, s.defaultName),
		OllamaAddress: host.String(),
		OllamaIsLocal: host.IsLocal(),

		History:          cmp.Or(string(preferences.History), historyNotAsked),
		HistoryRetention: cmp.Or(preferences.HistoryRetention, string(history.Forever)),

		ChecksForUpdates: !preferences.SkipsUpdateChecks,
	}, nil
}

func (s *SettingsService) SaveDisplayName(ctx context.Context, name string) (SettingsDTO, error) {
	if err := s.preferences.SaveDisplayName(ctx, strings.TrimSpace(name)); err != nil {
		s.logger.Error("save the display name", "error", err)
		return SettingsDTO{}, userMessage("Your name could not be saved. Try again.")
	}
	s.changed()
	return s.Load(ctx)
}

func (s *SettingsService) SaveOllamaAddress(ctx context.Context, address string) (SettingsDTO, error) {
	address = strings.TrimSpace(address)
	if address != "" {
		host, err := ollama.ParseHost(address)
		if err != nil {
			return SettingsDTO{}, userMessage("This address is not valid. Use one like http://127.0.0.1:11434.")
		}
		address = host.String()
	}
	if err := s.preferences.SaveOllamaAddress(ctx, address); err != nil {
		s.logger.Error("save the ollama address", "error", err)
		return SettingsDTO{}, userMessage("The address could not be saved. Try again.")
	}
	s.changed()
	return s.Load(ctx)
}

func (s *SettingsService) SaveHistory(ctx context.Context, isOn bool) (SettingsDTO, error) {
	choice := settings.HistoryOff
	if isOn {
		choice = settings.HistoryOn
	}
	if err := s.preferences.SaveHistoryChoice(ctx, choice); err != nil {
		s.logger.Error("save the history choice", "error", err)
		return SettingsDTO{}, userMessage("This choice could not be saved. Try again.")
	}
	s.changed()
	return s.Load(ctx)
}

func (s *SettingsService) SaveHistoryRetention(ctx context.Context, retention string) (SettingsDTO, error) {
	const message = userMessage("This choice could not be saved. Try again.")

	if err := history.Retention(retention).Validate(); err != nil {
		s.logger.Error("save the history retention", "error", err)
		return SettingsDTO{}, message
	}
	if err := s.preferences.SaveHistoryRetention(ctx, retention); err != nil {
		s.logger.Error("save the history retention", "error", err)
		return SettingsDTO{}, message
	}
	s.changed()
	return s.Load(ctx)
}

func (s *SettingsService) SaveUpdateChecks(ctx context.Context, isOn bool) (SettingsDTO, error) {
	if err := s.preferences.SaveUpdateChecks(ctx, isOn); err != nil {
		s.logger.Error("save the update checks", "error", err)
		return SettingsDTO{}, userMessage("This choice could not be saved. Try again.")
	}
	s.changed()
	return s.Load(ctx)
}
