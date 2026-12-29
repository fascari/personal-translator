package desktop

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/settings"
)

func fallbacksServiceFor(preferences settings.Store, changes *int) *FallbacksService {
	return NewFallbacksService(FallbacksOptions{
		Preferences: preferences,
		Logger:      slog.New(slog.DiscardHandler),
		Changed: func() {
			*changes++
		},
	})
}

func twoFallbacks() []FallbackDTO {
	return []FallbackDTO{
		{
			Provider: "ollama",
			Model:    "model-b",
		},
		{
			Provider: "chatgpt",
			Model:    "model-a",
		},
	}
}

func TestFallbacksService_ShouldKeepTheListInItsOrder(t *testing.T) {
	var changes int
	svc := fallbacksServiceFor(settings.New(openDatabase(t)), &changes)

	empty, err := svc.List(t.Context())
	require.NoError(t, err)
	require.NoError(t, svc.Save(t.Context(), twoFallbacks()))
	got, err := svc.List(t.Context())

	require.NoError(t, err)
	require.Equal(t, []FallbackDTO{}, empty)
	require.Equal(t, twoFallbacks(), got)
	require.Equal(t, 1, changes)
}

func TestFallbacksService_Save_ShouldKeepTheLastListWhenRefused(t *testing.T) {
	tests := []struct {
		name  string
		added FallbackDTO
	}{
		{
			name: "should refuse a provider it does not know",
			added: FallbackDTO{
				Provider: "other",
				Model:    "model-a",
			},
		},
		{
			name:  "should refuse an entry without a model",
			added: FallbackDTO{Provider: "ollama"},
		},
		{
			name:  "should refuse a repeated entry",
			added: twoFallbacks()[0],
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var changes int
			svc := fallbacksServiceFor(settings.New(openDatabase(t)), &changes)
			require.NoError(t, svc.Save(t.Context(), twoFallbacks()))

			err := svc.Save(t.Context(), append(twoFallbacks(), tt.added))
			got, listErr := svc.List(t.Context())

			require.EqualError(t, err, "The fallback list could not be saved. Try again.")
			require.NoError(t, listErr)
			require.Equal(t, twoFallbacks(), got)
			require.Equal(t, 1, changes)
		})
	}
}

func TestFallbacksService_ShouldReportStorageThatFailed(t *testing.T) {
	db := openDatabase(t)
	_, err := db.ExecContext(t.Context(), `DROP TABLE settings`)
	require.NoError(t, err)
	var changes int
	svc := fallbacksServiceFor(settings.New(db), &changes)

	saveErr := svc.Save(t.Context(), twoFallbacks())
	_, listErr := svc.List(t.Context())

	require.EqualError(t, saveErr, "The fallback list could not be saved. Try again.")
	require.EqualError(t, listErr, "The fallback list could not be read.")
	require.Zero(t, changes)
}
