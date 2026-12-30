package desktop

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
)

func settingsServiceFor(access ollamaAccess, changes *int) *SettingsService {
	return NewSettingsService(SettingsOptions{
		Preferences: access.preferences,
		Ollama:      access,
		DefaultName: "Ana Souza",
		OpenWindow:  func() {},
		Logger:      slog.New(slog.DiscardHandler),
		Changed: func() {
			*changes++
		},
	})
}

func TestSettingsService_SaveDisplayName_ShouldReturnToTheMacNameWhenCleared(t *testing.T) {
	var changes int
	svc := settingsServiceFor(ollamaAt(t, ""), &changes)

	named, err := svc.SaveDisplayName(t.Context(), " Ana ")
	require.NoError(t, err)
	cleared, err := svc.SaveDisplayName(t.Context(), " ")
	require.NoError(t, err)

	want := SettingsDTO{
		DisplayName:   "Ana",
		OllamaAddress: "http://127.0.0.1:11434",
		OllamaIsLocal: true,

		History:          "not_asked",
		HistoryRetention: "forever",

		ChecksForUpdates: true,
	}
	require.Equal(t, want, named)
	want.DisplayName = "Ana Souza"
	require.Equal(t, want, cleared)
	require.Equal(t, 2, changes)
}

func TestSettingsService_SaveOllamaAddress_ShouldSayWhereTextGoes(t *testing.T) {
	tests := []struct {
		name    string
		address string
		want    SettingsDTO
	}{
		{
			name:    "should say that another machine is not this Mac",
			address: "192.168.1.5",
			want: SettingsDTO{
				DisplayName:   "Ana Souza",
				OllamaAddress: "http://192.168.1.5:11434",

				History:          "not_asked",
				HistoryRetention: "forever",

				ChecksForUpdates: true,
			},
		},
		{
			name:    "should return to the address of the environment when cleared",
			address: " ",
			want: SettingsDTO{
				DisplayName:   "Ana Souza",
				OllamaAddress: "http://127.0.0.1:5000",
				OllamaIsLocal: true,

				History:          "not_asked",
				HistoryRetention: "forever",

				ChecksForUpdates: true,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var changes int
			svc := settingsServiceFor(ollamaAt(t, "127.0.0.1:5000"), &changes)

			got, err := svc.SaveOllamaAddress(t.Context(), tt.address)

			require.NoError(t, err)
			require.Equal(t, tt.want, got)
			require.Equal(t, 1, changes)
		})
	}
}

func TestSettingsService_SaveOllamaAddress_ShouldKeepTheLastOneWhenRefused(t *testing.T) {
	var changes int
	svc := settingsServiceFor(ollamaAt(t, ""), &changes)
	saved, err := svc.SaveOllamaAddress(t.Context(), "127.0.0.1:5000")
	require.NoError(t, err)

	_, refused := svc.SaveOllamaAddress(t.Context(), "https://ollama.com")
	got, err := svc.Load(t.Context())

	require.EqualError(t, refused, "This address is not valid. Use one like http://127.0.0.1:11434.")
	require.NoError(t, err)
	require.Equal(t, saved, got)
	require.Equal(t, 1, changes)
}

func TestSettingsService_Load_ShouldOpenWithAnUnusableAddress(t *testing.T) {
	var changes int

	got, err := settingsServiceFor(ollamaAt(t, "ftp://example.com"), &changes).Load(t.Context())

	require.NoError(t, err)
	require.Equal(t, SettingsDTO{
		DisplayName:      "Ana Souza",
		History:          "not_asked",
		HistoryRetention: "forever",

		ChecksForUpdates: true,
	}, got)
}

func TestSettingsService_ShouldReportAWriteThatFailed(t *testing.T) {
	db := openDatabase(t)
	_, err := db.ExecContext(t.Context(), `
		CREATE TRIGGER blocked BEFORE INSERT ON settings
		BEGIN SELECT RAISE(ABORT, 'blocked by the test'); END`)
	require.NoError(t, err)
	var changes int
	svc := settingsServiceFor(ollamaIn(db, ""), &changes)

	_, nameErr := svc.SaveDisplayName(t.Context(), "Bia")
	_, addressErr := svc.SaveOllamaAddress(t.Context(), "127.0.0.1:5000")
	_, historyErr := svc.SaveHistory(t.Context(), true)
	_, retentionErr := svc.SaveHistoryRetention(t.Context(), "7_days")
	_, updatesErr := svc.SaveUpdateChecks(t.Context(), false)

	require.EqualError(t, nameErr, "Your name could not be saved. Try again.")
	require.EqualError(t, addressErr, "The address could not be saved. Try again.")
	require.EqualError(t, historyErr, "This choice could not be saved. Try again.")
	require.EqualError(t, retentionErr, "This choice could not be saved. Try again.")
	require.EqualError(t, updatesErr, "This choice could not be saved. Try again.")
	require.Zero(t, changes)
}

func TestSettingsService_ShouldKeepTheHistoryChoices(t *testing.T) {
	var changes int
	svc := settingsServiceFor(ollamaAt(t, ""), &changes)
	want := SettingsDTO{
		DisplayName:   "Ana Souza",
		OllamaAddress: "http://127.0.0.1:11434",
		OllamaIsLocal: true,

		History:          "on",
		HistoryRetention: "forever",

		ChecksForUpdates: true,
	}

	on, err := svc.SaveHistory(t.Context(), true)
	require.NoError(t, err)
	require.Equal(t, want, on)

	kept, err := svc.SaveHistoryRetention(t.Context(), "30_days")
	require.NoError(t, err)
	want.HistoryRetention = "30_days"
	require.Equal(t, want, kept)

	off, err := svc.SaveHistory(t.Context(), false)
	require.NoError(t, err)
	want.History = "off"
	require.Equal(t, want, off)

	_, err = svc.SaveHistoryRetention(t.Context(), "2_days")
	require.EqualError(t, err, "This choice could not be saved. Try again.")
	loaded, err := svc.Load(t.Context())
	require.NoError(t, err)
	require.Equal(t, want, loaded)
	require.Equal(t, 3, changes)
}

func TestSettingsService_SaveUpdateChecks_ShouldKeepTheChoice(t *testing.T) {
	var changes int
	svc := settingsServiceFor(ollamaAt(t, ""), &changes)
	before, err := svc.Load(t.Context())
	require.NoError(t, err)

	saved, err := svc.SaveUpdateChecks(t.Context(), false)
	require.NoError(t, err)
	loaded, err := svc.Load(t.Context())

	require.NoError(t, err)
	want := before
	want.ChecksForUpdates = false
	require.Equal(t, want, saved)
	require.Equal(t, want, loaded)
	require.Equal(t, 1, changes)
}

func TestSettingsService_Open_ShouldOpenTheWindow(t *testing.T) {
	var opened int
	svc := NewSettingsService(SettingsOptions{
		OpenWindow: func() {
			opened++
		},
	})

	svc.Open()

	require.Equal(t, 1, opened)
}
