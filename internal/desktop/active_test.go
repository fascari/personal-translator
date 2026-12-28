package desktop

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/translate"
)

func TestActiveGenerator_ShouldSendTextOnlyToTheChosenProvider(t *testing.T) {
	tests := []struct {
		name         string
		active       string
		billing      connection.BillingClass
		wantProvider string
		wantFailure  string
	}{
		{
			name:         "should use Ollama when it is active",
			active:       "ollama",
			billing:      "local",
			wantProvider: "Ollama",
		},
		{
			name:         "should use ChatGPT when it is active",
			active:       "chatgpt",
			billing:      "local",
			wantProvider: "ChatGPT",
		},
		{
			name:        "should use nothing before a choice",
			billing:     "local",
			wantFailure: "Choose what translates your text first.",
		},
		{
			name:        "should refuse a provider it does not know",
			active:      "other",
			billing:     "local",
			wantFailure: "Choose what translates your text first.",
		},
		{
			name:        "should refuse a provider that charges per use",
			active:      "ollama",
			billing:     "metered",
			wantFailure: "The translation could not be completed. Try again.",
		},
		{
			name:        "should refuse a provider with unknown billing",
			active:      "ollama",
			billing:     "unknown",
			wantFailure: "The translation could not be completed. Try again.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			access := ollamaAt(t, "")
			local := ollamaConnection()
			local.BillingClass = tt.billing
			require.NoError(t, access.connections.Save(t.Context(), local))
			require.NoError(t, chatGPTRecords{store: access.connections}.Save(t.Context(), chatGPTAccount()))
			require.NoError(t, access.preferences.SaveActiveProvider(t.Context(), tt.active))
			h := newTranslationHarness(activeGenerator{
				preferences: access.preferences,
				connections: access.connections,
				generators: map[connection.Provider]translate.Generator{
					"chatgpt": fakeGenerator{
						provider: "ChatGPT",
						pieces:   []string{resultText},
					},
					"ollama": fakeGenerator{
						provider: "Ollama",
						pieces:   []string{resultText},
					},
				},
			}, true)

			got := h.service.Translate(t.Context(), translationRequest())

			require.Equal(t, tt.wantProvider, got.Provider)
			if tt.wantFailure == "" {
				require.Nil(t, got.Failure)
				return
			}
			require.Equal(t, &TranslationFailureDTO{
				Kind:    "other",
				Message: tt.wantFailure,
			}, got.Failure)
			require.Empty(t, h.emitted)
		})
	}
}

func TestActiveGenerator_ShouldAskForAChoiceWhenTheConnectionIsGone(t *testing.T) {
	access := ollamaAt(t, "")
	require.NoError(t, access.preferences.SaveActiveProvider(t.Context(), "ollama"))
	h := newTranslationHarness(activeGenerator{
		preferences: access.preferences,
		connections: access.connections,
		generators: map[connection.Provider]translate.Generator{
			"ollama": fakeGenerator{pieces: []string{resultText}},
		},
	}, true)

	got := h.service.Translate(t.Context(), translationRequest())

	require.Equal(t, TranslationDTO{
		Failure: &TranslationFailureDTO{
			Kind:    "other",
			Message: "Choose what translates your text first.",
		},
	}, got)
}

func TestActiveGenerator_ShouldNotAskForAChoiceWhenStorageFails(t *testing.T) {
	db := openDatabase(t)
	access := ollamaIn(db, "")
	require.NoError(t, access.preferences.SaveActiveProvider(t.Context(), "ollama"))
	_, err := db.ExecContext(t.Context(), `DROP TABLE connections`)
	require.NoError(t, err)
	h := newTranslationHarness(activeGenerator{
		preferences: access.preferences,
		connections: access.connections,
		generators: map[connection.Provider]translate.Generator{
			"ollama": fakeGenerator{pieces: []string{resultText}},
		},
	}, true)

	got := h.service.Translate(t.Context(), translationRequest())

	require.Equal(t, TranslationDTO{
		Failure: &TranslationFailureDTO{
			Kind:    "other",
			Message: "The translation could not be completed. Try again.",
		},
	}, got)
}

func TestActiveGenerator_ShouldAskForTheModelOfTheActiveConnection(t *testing.T) {
	access := ollamaAt(t, "")
	require.NoError(t, access.connections.Save(t.Context(), ollamaConnection()))
	require.NoError(t, chatGPTRecords{store: access.connections}.Save(t.Context(), chatGPTAccount()))
	require.NoError(t, access.connections.SaveModel(t.Context(), "CONN001", "model-a"))
	require.NoError(t, access.connections.SaveModel(t.Context(), "CONN002", "model-b"))
	var asked []string
	generator := fakeGenerator{
		pieces: []string{resultText},
		models: &asked,
	}
	h := newTranslationHarness(activeGenerator{
		preferences: access.preferences,
		connections: access.connections,
		generators: map[connection.Provider]translate.Generator{
			"chatgpt": generator,
			"ollama":  generator,
		},
	}, true)

	for _, provider := range []string{"chatgpt", "ollama"} {
		require.NoError(t, access.preferences.SaveActiveProvider(t.Context(), provider))
		require.Nil(t, h.service.Translate(t.Context(), translationRequest()).Failure)
	}

	require.Equal(t, []string{"model-a", "model-b"}, asked)
}
