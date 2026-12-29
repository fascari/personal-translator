package desktop

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/profile"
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
			wantFailure: "The request could not be completed. Try again.",
		},
		{
			name:        "should refuse a provider with unknown billing",
			active:      "ollama",
			billing:     "unknown",
			wantFailure: "The request could not be completed. Try again.",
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
			Message: "The request could not be completed. Try again.",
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

func TestActiveGenerator_ShouldKeepALocalOnlyProfileOnThisMac(t *testing.T) {
	const refused = "This profile uses only models on this Mac. Switch to Ollama on this Mac, or choose another profile."

	tests := []struct {
		name          string
		active        string
		ollamaAddress string
		want          TranslationDTO
	}{
		{
			name:   "should refuse ChatGPT",
			active: "chatgpt",
			want: TranslationDTO{
				Failure: &TranslationFailureDTO{
					Kind:    "local_only",
					Message: refused,
				},
			},
		},
		{
			name:          "should refuse Ollama on another machine",
			active:        "ollama",
			ollamaAddress: "http://192.0.2.1:11434",
			want: TranslationDTO{
				Failure: &TranslationFailureDTO{
					Kind:    "local_only",
					Message: refused,
				},
			},
		},
		{
			name:   "should use Ollama on this Mac",
			active: "ollama",
			want: TranslationDTO{
				Text:     resultText,
				Provider: "Ollama",
				Model:    "Model A",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := openDatabase(t)
			local := httptest.NewServer(fakeOllamaServer{})
			t.Cleanup(local.Close)
			access := ollamaIn(db, local.URL)
			require.NoError(t, access.connections.Save(t.Context(), ollamaConnection()))
			require.NoError(t, chatGPTRecords{store: access.connections}.Save(t.Context(), chatGPTAccount()))
			require.NoError(t, access.preferences.SaveActiveProvider(t.Context(), tt.active))
			require.NoError(t, access.preferences.SaveOllamaAddress(t.Context(), tt.ollamaAddress))
			remote := &recordingServer{next: fakeChatGPTServer{
				status: http.StatusOK,
				body:   translationStream,
			}}
			h := newTranslationHarness(activeGenerator{
				preferences: access.preferences,
				connections: access.connections,
				generators: map[connection.Provider]translate.Generator{
					"chatgpt": newChatGPTGenerator(t, remote),
					"ollama":  ollamaGenerator{access: access},
				},
			}, true)
			h.service.profiles = profile.NewStore(db, time.Now)
			private, err := h.service.profiles.Create(t.Context(), profile.Profile{
				Name:      "Private",
				LocalOnly: true,
			})
			require.NoError(t, err)
			request := translationRequest()
			request.ProfileID = private.ID

			got := h.service.Translate(t.Context(), request)

			require.Equal(t, tt.want, got)
			require.Empty(t, remote.received())
		})
	}
}
