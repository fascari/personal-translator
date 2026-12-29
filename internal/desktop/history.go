package desktop

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/fascari/personal-translator/internal/history"
	"github.com/fascari/personal-translator/internal/settings"
)

type (
	HistoryQueryDTO struct {
		Search string `json:"search"`
		Before int64  `json:"before"`
	}

	HistoryEntryDTO struct {
		ID             int64  `json:"id"`
		CreatedAt      string `json:"createdAt"`
		Operation      string `json:"operation"`
		SourceLanguage string `json:"sourceLanguage"`
		TargetLanguage string `json:"targetLanguage"`
		Tone           string `json:"tone"`
		Profile        string `json:"profile"`
		Provider       string `json:"provider"`
		Model          string `json:"model"`
		Source         string `json:"source"`
		Result         string `json:"result"`
		Rating         string `json:"rating"`
	}

	HistoryPageDTO struct {
		Entries []HistoryEntryDTO `json:"entries"`
		HasMore bool              `json:"hasMore"`
	}

	HistoryOptions struct {
		Entries history.Store
		Logger  *slog.Logger
		Changed func()
	}

	HistoryService struct {
		entries history.Store
		logger  *slog.Logger
		changed func()
	}
)

func NewHistoryService(opts HistoryOptions) *HistoryService {
	return &HistoryService{
		entries: opts.Entries,
		logger:  opts.Logger,
		changed: opts.Changed,
	}
}

func (s *HistoryService) List(ctx context.Context, q HistoryQueryDTO) (HistoryPageDTO, error) {
	page, err := s.entries.List(ctx, history.Query(q))
	if err != nil {
		s.logger.Error("list the history", "error", err)
		return HistoryPageDTO{}, userMessage("The history could not be read.")
	}
	listed := HistoryPageDTO{
		Entries: make([]HistoryEntryDTO, 0, len(page.Entries)),
		HasMore: page.HasMore,
	}
	for _, e := range page.Entries {
		listed.Entries = append(listed.Entries, newHistoryEntryDTO(e))
	}
	return listed, nil
}

func (s *HistoryService) Rate(ctx context.Context, id int64, rating string) error {
	err := s.entries.Rate(ctx, id, history.Rating(rating))
	if errors.Is(err, history.ErrNotFound) {
		return userMessage("This result is no longer in the history.")
	}
	if err != nil {
		s.logger.Error("rate a history entry", "error", err)
		return userMessage("The rating could not be saved. Try again.")
	}
	return nil
}

func (s *HistoryService) Delete(ctx context.Context, id int64) error {
	err := s.entries.Delete(ctx, id)
	if err != nil && !errors.Is(err, history.ErrNotFound) {
		s.logger.Error("delete a history entry", "error", err)
		return userMessage("The entry could not be deleted. Try again.")
	}
	return nil
}

func (s *HistoryService) Clear(ctx context.Context) error {
	if err := s.entries.Clear(ctx); err != nil {
		s.logger.Error("clear the history", "error", err)
		return userMessage("The history could not be deleted. Try again.")
	}
	s.changed()
	return nil
}

func deleteExpiredHistory(ctx context.Context, logger *slog.Logger, entries history.Store, preferences settings.Store) {
	saved, err := preferences.Preferences(ctx)
	if err != nil {
		logger.Error("read the history retention", "error", err)
		return
	}
	if err := entries.DeleteExpired(ctx, history.Retention(saved.HistoryRetention)); err != nil {
		logger.Error("delete expired history", "error", err)
	}
}

func newHistoryEntryDTO(e history.Entry) HistoryEntryDTO {
	return HistoryEntryDTO{
		ID:             e.ID,
		CreatedAt:      e.CreatedAt.Format(time.RFC3339),
		Operation:      e.Operation,
		SourceLanguage: e.SourceLanguage,
		TargetLanguage: e.TargetLanguage,
		Tone:           e.Tone,
		Profile:        e.Profile,
		Provider:       e.Provider,
		Model:          e.Model,
		Source:         e.Source,
		Result:         e.Result,
		Rating:         string(e.Rating),
	}
}
