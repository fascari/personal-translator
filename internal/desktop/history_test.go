package desktop

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/history"
)

var (
	//go:embed testdata/history_entry_dto.json
	historyEntryDTO string
)

type (
	historySwitch bool

	historyHarness struct {
		service      *HistoryService
		translations *translationHarness
		db           *sql.DB
		logs         *bytes.Buffer
		changes      int
	}
)

func (s historySwitch) SavesHistory(context.Context) (bool, error) {
	return bool(s), nil
}

func newHistoryHarness(t *testing.T, isOn historySwitch) *historyHarness {
	t.Helper()

	h := &historyHarness{
		db:   openDatabase(t),
		logs: &bytes.Buffer{},
	}
	entries := history.NewStore(h.db, func() time.Time {
		return time.Date(2026, time.December, 22, 0, 0, 0, 0, time.UTC)
	}, isOn)
	h.service = NewHistoryService(HistoryOptions{
		Entries: entries,
		Logger:  slog.New(slog.NewTextHandler(h.logs, nil)),
		Changed: func() {
			h.changes++
		},
	})
	h.translations = newTranslationHarness(fakeGenerator{
		provider: "Provider B",
		pieces:   []string{resultText},
	}, true)
	h.translations.service.history = entries
	return h
}

func (h *historyHarness) list(t *testing.T) HistoryPageDTO {
	t.Helper()

	page, err := h.service.List(t.Context(), HistoryQueryDTO{})
	require.NoError(t, err)
	return page
}

func TestHistoryService_List_ShouldShowEachCompletedResult(t *testing.T) {
	h := newHistoryHarness(t, true)

	got := h.translations.service.Translate(t.Context(), translationRequest())

	require.Equal(t, TranslationDTO{
		Text:     resultText,
		Provider: "Provider B",
		Model:    "Model A",

		HistoryID: 1,
	}, got)
	page := h.list(t)
	require.False(t, page.HasMore)
	require.Len(t, page.Entries, 1)
	encoded, err := json.Marshal(page.Entries[0])
	require.NoError(t, err)
	require.JSONEq(t, historyEntryDTO, string(encoded))
	require.NotContains(t, h.translations.logs.String(), sourceText)
}

func TestHistoryService_List_ShouldStayEmptyWithoutACompletedResult(t *testing.T) {
	tests := []struct {
		name   string
		isOn   historySwitch
		cancel bool
		text   string
	}{
		{
			name: "should save nothing while history is off",
			text: sourceText,
		},
		{
			name:   "should save nothing when cancelled",
			isOn:   true,
			cancel: true,
			text:   sourceText,
		},
		{
			name: "should save nothing when the request failed",
			isOn: true,
			text: " ",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHistoryHarness(t, tt.isOn)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tt.cancel {
				h.translations.onEmit = cancel
			}
			request := translationRequest()
			request.Text = tt.text

			got := h.translations.service.Translate(ctx, request)

			require.False(t, got.HistoryFailed)
			require.Zero(t, got.HistoryID)
			require.Equal(t, HistoryPageDTO{Entries: []HistoryEntryDTO{}}, h.list(t))
		})
	}
}

func TestTranslationsService_Translate_ShouldShowAResultItCouldNotSave(t *testing.T) {
	h := newHistoryHarness(t, true)
	_, err := h.db.ExecContext(t.Context(), `
		CREATE TRIGGER blocked BEFORE INSERT ON history_entries
		BEGIN SELECT RAISE(ABORT, 'blocked by the test'); END`)
	require.NoError(t, err)

	got := h.translations.service.Translate(t.Context(), translationRequest())

	require.Equal(t, TranslationDTO{
		Text:     resultText,
		Provider: "Provider B",
		Model:    "Model A",

		HistoryFailed: true,
	}, got)
	require.Contains(t, h.translations.logs.String(), "blocked by the test")
	for _, private := range []string{sourceText, resultText} {
		require.NotContains(t, h.translations.logs.String(), private)
	}
}

func TestHistoryService_Rate_ShouldRateTheResultJustShown(t *testing.T) {
	h := newHistoryHarness(t, true)
	h.translations.service.Translate(t.Context(), translationRequest())
	shown := h.translations.service.Translate(t.Context(), translationRequest())
	want := h.list(t)
	want.Entries[0].Rating = "liked"

	require.NoError(t, h.service.Rate(t.Context(), shown.HistoryID, "liked"))

	require.Equal(t, want, h.list(t))
}

func TestHistoryService_Rate_ShouldSayWhyItCouldNot(t *testing.T) {
	h := newHistoryHarness(t, true)
	h.translations.service.Translate(t.Context(), translationRequest())
	want := h.list(t)

	unknownErr := h.service.Rate(t.Context(), 1, "adored")
	goneErr := h.service.Rate(t.Context(), 2, "liked")

	require.EqualError(t, unknownErr, "The rating could not be saved. Try again.")
	require.EqualError(t, goneErr, "This result is no longer in the history.")
	require.Equal(t, want, h.list(t))
	require.Contains(t, h.logs.String(), "adored")
}

func TestHistoryService_Delete_ShouldAcceptAnEntryThatIsGone(t *testing.T) {
	h := newHistoryHarness(t, true)
	h.translations.service.Translate(t.Context(), translationRequest())
	h.translations.service.Translate(t.Context(), translationRequest())

	both := h.list(t).Entries

	require.NoError(t, h.service.Delete(t.Context(), 1))
	require.NoError(t, h.service.Delete(t.Context(), 1))

	require.Len(t, both, 2)
	require.Equal(t, HistoryPageDTO{Entries: both[:1]}, h.list(t))
}

func TestHistoryService_Clear_ShouldTellTheWindows(t *testing.T) {
	h := newHistoryHarness(t, true)
	h.translations.service.Translate(t.Context(), translationRequest())

	require.NoError(t, h.service.Clear(t.Context()))

	require.Empty(t, h.list(t).Entries)
	require.Equal(t, 1, h.changes)
}

func TestHistoryService_ShouldReportWhatItCouldNotDo(t *testing.T) {
	h := newHistoryHarness(t, true)
	h.translations.service.Translate(t.Context(), translationRequest())
	_, err := h.db.ExecContext(t.Context(), `
		CREATE TRIGGER blocked BEFORE DELETE ON history_entries
		BEGIN SELECT RAISE(ABORT, 'blocked by the test'); END`)
	require.NoError(t, err)

	deleteErr := h.service.Delete(t.Context(), 1)
	clearErr := h.service.Clear(t.Context())

	require.EqualError(t, deleteErr, "The entry could not be deleted. Try again.")
	require.EqualError(t, clearErr, "The history could not be deleted. Try again.")
	require.Len(t, h.list(t).Entries, 1)
	require.Zero(t, h.changes)

	_, err = h.db.ExecContext(t.Context(), `DROP TABLE history_entries`)
	require.NoError(t, err)
	_, listErr := h.service.List(t.Context(), HistoryQueryDTO{})
	require.EqualError(t, listErr, "The history could not be read.")
	require.Contains(t, h.logs.String(), "blocked by the test")
}
