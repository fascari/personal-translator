package desktop

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/profile"
	"github.com/fascari/personal-translator/internal/settings"
	"github.com/fascari/personal-translator/internal/translate"
)

func TestChainGenerator_ShouldSendTextOnlyToTheChosenProvider(t *testing.T) {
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
			h := newTranslationHarness(chainGenerator{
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

func TestChainGenerator_ShouldAskForAChoiceWhenTheConnectionIsGone(t *testing.T) {
	access := ollamaAt(t, "")
	require.NoError(t, access.preferences.SaveActiveProvider(t.Context(), "ollama"))
	h := newTranslationHarness(chainGenerator{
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

func TestChainGenerator_ShouldNotAskForAChoiceWhenStorageFails(t *testing.T) {
	db := openDatabase(t)
	access := ollamaIn(db, "")
	require.NoError(t, access.preferences.SaveActiveProvider(t.Context(), "ollama"))
	_, err := db.ExecContext(t.Context(), `DROP TABLE connections`)
	require.NoError(t, err)
	h := newTranslationHarness(chainGenerator{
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

func TestChainGenerator_ShouldAskForTheModelOfTheActiveConnection(t *testing.T) {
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
	h := newTranslationHarness(chainGenerator{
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

func TestChainGenerator_ShouldKeepALocalOnlyProfileOnThisMac(t *testing.T) {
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
			h := newTranslationHarness(chainGenerator{
				preferences: access.preferences,
				connections: access.connections,
				generators: map[connection.Provider]translate.Generator{
					"chatgpt": newChatGPTGenerator(t, remote),
					"ollama":  ollamaGenerator{access: access},
				},
			}, true)
			h.service.profiles = profile.NewStore(db, time.Now)

			got := h.service.Translate(t.Context(), localOnlyRequest(t, h))

			require.Equal(t, tt.want, got)
			require.Empty(t, remote.received())
		})
	}
}

func chainHarness(t *testing.T, chatGPT, local translate.Generator, fallbacks ...settings.Fallback) (*translationHarness, ollamaAccess) {
	t.Helper()

	db := openDatabase(t)
	access := ollamaIn(db, "")
	require.NoError(t, access.connections.Save(t.Context(), ollamaConnection()))
	require.NoError(t, chatGPTRecords{store: access.connections}.Save(t.Context(), chatGPTAccount()))
	require.NoError(t, access.preferences.SaveActiveProvider(t.Context(), "chatgpt"))
	require.NoError(t, access.preferences.SaveFallbacks(t.Context(), fallbacks))
	h := newTranslationHarness(chainGenerator{
		preferences: access.preferences,
		connections: access.connections,
		generators: map[connection.Provider]translate.Generator{
			"chatgpt": chatGPT,
			"ollama":  local,
		},
		logger: slog.New(slog.DiscardHandler),
	}, true)
	h.service.profiles = profile.NewStore(db, time.Now)
	return h, access
}

func ollamaFallback() settings.Fallback {
	return settings.Fallback{
		Provider: "ollama",
		Model:    "Model A",
	}
}

func failingGenerator(provider string, err error) fakeGenerator {
	return fakeGenerator{
		provider: provider,
		pieces:   []string{"PARTIAL"},
		err:      err,
	}
}

func TestChainGenerator_ShouldAnswerWithTheNextProviderAfterALimit(t *testing.T) {
	var prompts []translate.Prompt
	h, _ := chainHarness(t, failingGenerator("ChatGPT", translate.ErrUsageLimit), fakeGenerator{
		provider: "Ollama",
		pieces:   []string{resultText},
		prompts:  &prompts,
	}, ollamaFallback())

	got := h.service.Translate(t.Context(), translationRequest())

	require.Equal(t, TranslationDTO{
		Text:     resultText,
		Provider: "Ollama",
		Model:    "Model A",

		OtherFailures: []FailedAttemptDTO{
			{
				Provider: "ChatGPT",
				Message:  "The usage limit of this account was reached.",
			},
		},
	}, got)
	require.Equal(t, []TranslationDeltaDTO{
		{
			RequestID: requestID001,
			Provider:  "ChatGPT",
			Model:     "Model A",
			Text:      "PARTIAL",
		},
		{
			RequestID: requestID001,
			Provider:  "Ollama",
			Model:     "Model A",
			Attempt:   1,
		},
		{
			RequestID: requestID001,
			Provider:  "Ollama",
			Model:     "Model A",
			Text:      resultText,
			Attempt:   1,
		},
	}, h.emitted)
	require.Len(t, prompts, 1)
	require.True(t, prompts[0].ExactModel)
	require.Contains(t, h.logs.String(), "The usage limit of this account was reached.")
	require.NotContains(t, h.logs.String(), "PARTIAL")
}

func TestChainGenerator_ShouldExplainEachFailureWhenAllFail(t *testing.T) {
	h, _ := chainHarness(
		t,
		failingGenerator("ChatGPT", translate.ErrUsageLimit),
		failingGenerator("Ollama", translate.ErrNotRunning),
		ollamaFallback(),
	)

	got := h.service.Translate(t.Context(), translationRequest())

	require.Equal(t, TranslationDTO{
		OtherFailures: []FailedAttemptDTO{
			{
				Provider: "Ollama",
				Model:    "Model A",
				Message:  "The provider is not running.",
			},
		},
		Failure: &TranslationFailureDTO{
			Kind:    "usage_limit",
			Message: "The usage limit of this account was reached.",
		},
	}, got)
}

func TestChainGenerator_ShouldFallBackOnlyFromAFailureAnotherProviderCanFix(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "should move on after a usage limit",
			err:  translate.ErrUsageLimit,
			want: "Ollama",
		},
		{
			name: "should move on when the provider is unavailable",
			err:  translate.ErrUnavailable,
			want: "Ollama",
		},
		{
			name: "should move on when the provider is not running",
			err:  translate.ErrNotRunning,
			want: "Ollama",
		},
		{
			name: "should move on when the connection drops",
			err:  translate.ErrInterrupted,
			want: "Ollama",
		},
		{
			name: "should move on without a model",
			err:  translate.ErrNoModel,
			want: "Ollama",
		},
		{
			name: "should move on when the model is gone",
			err:  translate.ErrModelGone,
			want: "Ollama",
		},
		{
			name: "should move on after a timeout",
			err:  translate.ErrTimedOut,
			want: "Ollama",
		},
		{
			name: "should stop when a sign-in is needed",
			err:  translate.ErrSignInRequired,
		},
		{
			name: "should stop when plan usage is off",
			err:  translate.ErrNotEnabled,
		},
		{
			name: "should stop when the account is not allowed",
			err:  translate.ErrNotAllowed,
		},
		{
			name: "should stop when the text is rejected",
			err:  translate.ErrTextRejected,
		},
		{
			name: "should stop when the model refuses",
			err:  translate.ErrRefused,
		},
		{
			name: "should stop at an incomplete answer",
			err:  translate.ErrIncomplete,
		},
		{
			name: "should stop at an error it does not know",
			err:  errors.New("database is locked"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := chainHarness(t, failingGenerator("ChatGPT", tt.err), fakeGenerator{
				provider: "Ollama",
				pieces:   []string{resultText},
			}, ollamaFallback())

			got := h.service.Translate(t.Context(), translationRequest())

			require.Equal(t, tt.want, got.Provider)
			require.Equal(t, tt.want == "", got.Failure != nil)
		})
	}
}

func TestChainGenerator_ShouldNotFallBackAfterACancel(t *testing.T) {
	var asked []string
	h, _ := chainHarness(t, failingGenerator("ChatGPT", translate.ErrUnavailable), fakeGenerator{
		pieces: []string{resultText},
		models: &asked,
	}, ollamaFallback())
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	h.onEmit = cancel

	got := h.service.Translate(ctx, translationRequest())

	require.Equal(t, TranslationDTO{Cancelled: true}, got)
	require.Empty(t, asked)
}

func localOnlyRequest(t *testing.T, h *translationHarness) TranslationRequestDTO {
	t.Helper()
	private, err := h.service.profiles.Create(t.Context(), profile.Profile{
		Name:      "Private",
		LocalOnly: true,
	})
	require.NoError(t, err)
	request := translationRequest()
	request.ProfileID = private.ID
	return request
}

func TestChainGenerator_ShouldRefuseOnceWhenNothingLocalIsListed(t *testing.T) {
	var asked []string
	h, _ := chainHarness(t, fakeGenerator{
		pieces: []string{resultText},
		models: &asked,
	}, fakeGenerator{}, settings.Fallback{
		Provider: "chatgpt",
		Model:    "model-b",
	})

	got := h.service.Translate(t.Context(), localOnlyRequest(t, h))

	require.Equal(t, TranslationDTO{
		Failure: &TranslationFailureDTO{
			Kind:    "local_only",
			Message: "This profile uses only models on this Mac. Switch to Ollama on this Mac, or choose another profile.",
		},
	}, got)
	require.Empty(t, asked)
}

func TestChainGenerator_ShouldUseTheLocalFallbackOfALocalOnlyProfile(t *testing.T) {
	var asked []string
	h, _ := chainHarness(t, fakeGenerator{
		pieces: []string{resultText},
		models: &asked,
	}, fakeGenerator{
		provider: "Ollama",
		pieces:   []string{resultText},
	}, settings.Fallback{
		Provider: "chatgpt",
		Model:    "model-b",
	}, ollamaFallback())

	got := h.service.Translate(t.Context(), localOnlyRequest(t, h))

	require.Equal(t, TranslationDTO{
		Text:     resultText,
		Provider: "Ollama",
		Model:    "Model A",
	}, got)
	require.Empty(t, asked)
}

func TestChainGenerator_ShouldSkipAFallbackItCannotUse(t *testing.T) {
	needsSignIn := ollamaConnection()
	needsSignIn.Status = connection.StatusNeedsSignIn
	metered := ollamaConnection()
	metered.BillingClass = "metered"
	unknownBilling := ollamaConnection()
	unknownBilling.BillingClass = "unknown"
	other := ollamaConnection()
	other.ID = "CONN003"
	other.Provider = "other"

	tests := []struct {
		name     string
		saved    connection.Connection
		fallback settings.Fallback
	}{
		{
			name:     "should skip one that needs a sign-in",
			saved:    needsSignIn,
			fallback: ollamaFallback(),
		},
		{
			name:     "should skip one that charges per use",
			saved:    metered,
			fallback: ollamaFallback(),
		},
		{
			name:     "should skip one with unknown billing",
			saved:    unknownBilling,
			fallback: ollamaFallback(),
		},
		{
			name:  "should skip a provider it does not know",
			saved: other,
			fallback: settings.Fallback{
				Provider: "other",
				Model:    "Model A",
			},
		},
		{
			name:  "should skip one without a connection",
			saved: ollamaConnection(),
			fallback: settings.Fallback{
				Provider: "missing",
				Model:    "Model A",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var asked []string
			h, access := chainHarness(t, failingGenerator("ChatGPT", translate.ErrUsageLimit), fakeGenerator{
				pieces: []string{resultText},
				models: &asked,
			}, tt.fallback)
			require.NoError(t, access.connections.Delete(t.Context(), ollamaConnection().ID))
			require.NoError(t, access.connections.Save(t.Context(), tt.saved))

			got := h.service.Translate(t.Context(), translationRequest())

			require.Equal(t, TranslationDTO{
				Failure: &TranslationFailureDTO{
					Kind:    "usage_limit",
					Message: "The usage limit of this account was reached.",
				},
			}, got)
			require.Empty(t, asked)
		})
	}
}

func TestChainGenerator_ShouldAnswerWithTheActiveProviderWhenTheListCannotBeRead(t *testing.T) {
	db := openDatabase(t)
	access := ollamaIn(db, "")
	require.NoError(t, access.connections.Save(t.Context(), ollamaConnection()))
	require.NoError(t, access.preferences.SaveActiveProvider(t.Context(), "ollama"))
	_, err := db.ExecContext(t.Context(), `INSERT INTO settings (key, value) VALUES ('fallbacks', '[')`)
	require.NoError(t, err)
	var logs bytes.Buffer
	h := newTranslationHarness(chainGenerator{
		preferences: access.preferences,
		connections: access.connections,
		generators: map[connection.Provider]translate.Generator{
			"ollama": fakeGenerator{
				provider: "Ollama",
				pieces:   []string{resultText},
			},
		},
		logger: slog.New(slog.NewTextHandler(&logs, nil)),
	}, true)

	got := h.service.Translate(t.Context(), translationRequest())

	require.Equal(t, TranslationDTO{
		Text:     resultText,
		Provider: "Ollama",
		Model:    "Model A",
	}, got)
	require.Contains(t, logs.String(), "read the fallbacks")
}

func TestChainGenerator_ShouldExplainAFallbackWithoutText(t *testing.T) {
	h, _ := chainHarness(
		t,
		failingGenerator("ChatGPT", translate.ErrUsageLimit),
		fakeGenerator{provider: "Ollama"},
		ollamaFallback(),
	)

	got := h.service.Translate(t.Context(), translationRequest())

	require.Equal(t, TranslationDTO{
		OtherFailures: []FailedAttemptDTO{
			{
				Provider: "Ollama",
				Model:    "Model A",
				Message:  "The model returned no text. Try again.",
			},
		},
		Failure: &TranslationFailureDTO{
			Kind:    "usage_limit",
			Message: "The usage limit of this account was reached.",
		},
	}, got)
}

func TestChainGenerator_ShouldNeverReplaceAListedModel(t *testing.T) {
	server := httptest.NewServer(fakeOllamaServer{})
	t.Cleanup(server.Close)
	h, _ := chainHarness(
		t,
		failingGenerator("ChatGPT", translate.ErrUsageLimit),
		ollamaGenerator{access: ollamaAt(t, server.URL)},
		settings.Fallback{
			Provider: "ollama",
			Model:    "Model Z",
		},
		settings.Fallback{
			Provider: "ollama",
			Model:    "Model B",
		},
	)

	got := h.service.Translate(t.Context(), translationRequest())

	require.Equal(t, TranslationDTO{
		Text:     resultText,
		Provider: "Ollama",
		Model:    "Model B",

		OtherFailures: []FailedAttemptDTO{
			{
				Provider: "ChatGPT",
				Message:  "The usage limit of this account was reached.",
			},
			{
				Provider: "Ollama",
				Model:    "Model Z",
				Message:  "This model is not available anymore.",
			},
		},
	}, got)
}

func TestChainGenerator_ShouldNotAskTheDefaultModelAgain(t *testing.T) {
	const limit = "The usage limit of this account was reached."

	tests := []struct {
		name   string
		active string
		listed string
		want   []FailedAttemptDTO
	}{
		{
			name:   "should skip the default when it is listed by name",
			listed: "model-a",
			want: []FailedAttemptDTO{
				{
					Provider: "ChatGPT",
					Model:    "model-a",
					Message:  limit,
				},
			},
		},
		{
			name:   "should not replace a listed model that is gone with the default",
			active: "model-retired",
			listed: "model-retired",
			want: []FailedAttemptDTO{
				{
					Provider: "ChatGPT",
					Model:    "model-a",
					Message:  limit,
				},
				{
					Provider: "ChatGPT",
					Model:    "model-retired",
					Message:  "This model is not available anymore.",
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := &recordingServer{next: fakeChatGPTServer{
				status: http.StatusTooManyRequests,
				body:   []byte(`{"error":{"code":"subscription_sharing_usage_limit_exceeded"}}`),
			}}
			h, access := chainHarness(t, newChatGPTGenerator(t, server), fakeGenerator{
				provider: "Ollama",
				pieces:   []string{resultText},
			}, settings.Fallback{
				Provider: "chatgpt",
				Model:    tt.listed,
			}, ollamaFallback())
			require.NoError(t, access.connections.SaveModel(t.Context(), "CONN001", tt.active))

			got := h.service.Translate(t.Context(), translationRequest())

			require.Equal(t, TranslationDTO{
				Text:     resultText,
				Provider: "Ollama",
				Model:    "Model A",

				OtherFailures: tt.want,
			}, got)
			asked := slices.DeleteFunc(server.received(), func(r chatGPTRequest) bool {
				return r.body == ""
			})
			require.Len(t, asked, 1)
		})
	}
}
