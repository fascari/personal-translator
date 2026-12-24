package desktop

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/keychain/keychaintest"
	"github.com/fascari/personal-translator/internal/openai"
	"github.com/fascari/personal-translator/internal/translate"
)

const (
	requestID001 = "REQ001"
	sourceText   = "SOURCE TEXT"
	resultText   = "RESULT TEXT"
)

var (
	//go:embed testdata/credentials.json
	credentialsFile []byte
	//go:embed testdata/translation_stream.sse
	translationStream []byte
)

type (
	fakeGenerator struct {
		provider string
		pieces   []string
		err      error
	}

	fakeChatGPTServer struct {
		status int
		body   []byte
	}

	failingResponses struct {
		err error
	}

	translationHarness struct {
		service *TranslationsService
		logs    *bytes.Buffer
		emitted []TranslationDeltaDTO
	}
)

func (f fakeGenerator) Generate(_ context.Context, _ translate.Prompt, onDelta func(translate.Delta)) (translate.Result, error) {
	var text string
	for _, piece := range f.pieces {
		text += piece
		onDelta(translate.Delta{
			Provider: f.provider,
			Model:    "Model A",
			Text:     piece,
		})
	}
	return translate.Result{
		Text:         text,
		Provider:     f.provider,
		Model:        "Model A",
		PromptTokens: 42,
	}, f.err
}

func (f fakeChatGPTServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/v1/models" {
		_, _ = io.WriteString(w, `{"models":[{"slug":"model-a","display_name":"Model A","visibility":"list"}]}`)
		return
	}
	w.WriteHeader(f.status)
	_, _ = w.Write(f.body)
}

func (f failingResponses) Stream(context.Context, openai.ResponseRequest, func(openai.ResponseDelta)) (openai.Response, error) {
	return openai.Response{}, f.err
}

func newTranslationHarness(generator translate.Generator, development bool) *translationHarness {
	h := &translationHarness{logs: &bytes.Buffer{}}
	h.service = NewTranslationsService(TranslationsOptions{
		Translator: translate.New(generator),
		Emit: func(delta TranslationDeltaDTO) {
			h.emitted = append(h.emitted, delta)
		},
		Logger: slog.New(slog.NewTextHandler(h.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		IsDevelopment: func() bool {
			return development
		},
	})
	return h
}

func newChatGPTGenerator(t *testing.T, server fakeChatGPTServer) chatGPTGenerator {
	t.Helper()

	secrets := keychaintest.NewMemory()
	require.NoError(t, secrets.Save("CONN001", credentialsFile))
	records := chatGPTRecords{store: openConnections(t)}
	account := chatGPTAccount()
	account.Metadata = []byte(`{"client_id":"oaiapp_001","sub":"user_001","plan_usage_enabled":true}`)
	require.NoError(t, records.Save(t.Context(), account))

	endpoint := httptest.NewTLSServer(server)
	t.Cleanup(endpoint.Close)
	return chatGPTGenerator{
		responses: openai.NewResponses(openai.ResponsesOptions{
			Session: openai.NewSession(openai.SessionOptions{
				Accounts: openai.NewAccounts(records, chatGPTSecrets{Secrets: secrets}),
				Now: func() time.Time {
					return savedAt
				},
			}),
			BaseURL:    endpoint.URL + "/v1",
			HTTPClient: endpoint.Client(),
		}),
	}
}

func translationRequest() TranslationRequestDTO {
	return TranslationRequestDTO{
		ID:   requestID001,
		Text: sourceText,
	}
}

func TestTranslationsService_Translate_ShouldWorkTheSameForEachProvider(t *testing.T) {
	tests := []struct {
		name      string
		generator func(t *testing.T) translate.Generator
		provider  string
	}{
		{
			name: "should translate with ChatGPT",
			generator: func(t *testing.T) translate.Generator {
				t.Helper()
				return newChatGPTGenerator(t, fakeChatGPTServer{
					status: http.StatusOK,
					body:   translationStream,
				})
			},
			provider: "ChatGPT",
		},
		{
			name: "should translate with a provider it knows nothing about",
			generator: func(*testing.T) translate.Generator {
				return fakeGenerator{
					provider: "Provider B",
					pieces:   []string{"RESULT ", "TEXT"},
				}
			},
			provider: "Provider B",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newTranslationHarness(tt.generator(t), true)

			got, err := h.service.Translate(t.Context(), translationRequest())

			require.NoError(t, err)
			require.Equal(t, TranslationDTO{
				Text:     resultText,
				Provider: tt.provider,
				Model:    "Model A",
			}, got)
			require.Equal(t, []TranslationDeltaDTO{
				{
					RequestID: requestID001,
					Provider:  tt.provider,
					Model:     "Model A",
					Text:      "RESULT ",
				},
				{
					RequestID: requestID001,
					Provider:  tt.provider,
					Model:     "Model A",
					Text:      "TEXT",
				},
			}, h.emitted)
			require.Contains(t, h.logs.String(), "prompt_tokens=42")
			for _, private := range []string{sourceText, "RESULT", "SECRET", "text_to_transform"} {
				require.NotContains(t, h.logs.String(), private)
			}
		})
	}
}

func TestTranslationsService_Translate_ShouldLogNothingOutsideDevelopment(t *testing.T) {
	h := newTranslationHarness(fakeGenerator{pieces: []string{resultText}}, false)

	_, err := h.service.Translate(t.Context(), translationRequest())

	require.NoError(t, err)
	require.Empty(t, h.logs.String())
}

func TestTranslationsService_Translate_ShouldKeepAFailureOutOfTheLogAndTheUI(t *testing.T) {
	h := newTranslationHarness(newChatGPTGenerator(t, fakeChatGPTServer{
		status: http.StatusTooManyRequests,
		body:   []byte(`{"error":{"code":"subscription_sharing_usage_limit_exceeded","message":"SOURCE TEXT SECRET"}}`),
	}), true)

	got, err := h.service.Translate(t.Context(), translationRequest())

	require.EqualError(t, err, "The usage limit of this account was reached. Check its plan usage and try again later.")
	require.Empty(t, got)
	require.Contains(t, h.logs.String(), "subscription_sharing_usage_limit_exceeded")
	require.Contains(t, h.logs.String(), "429")
	for _, private := range []string{sourceText, "SECRET"} {
		require.NotContains(t, h.logs.String(), private)
	}
}

func TestTranslationsService_Translate_ShouldKeepDiagnosticsOutOfAReleaseLog(t *testing.T) {
	h := newTranslationHarness(newChatGPTGenerator(t, fakeChatGPTServer{
		status: http.StatusTooManyRequests,
		body:   []byte(`{"error":{"code":"subscription_sharing_usage_limit_exceeded"}}`),
	}), false)

	_, err := h.service.Translate(t.Context(), translationRequest())

	require.Error(t, err)
	require.Contains(t, h.logs.String(), "The usage limit of this account was reached.")
	for _, diagnostic := range []string{"429", "subscription_sharing", "request id"} {
		require.NotContains(t, h.logs.String(), diagnostic)
	}
}

func TestTranslationsService_Translate_ShouldExplainAFailure(t *testing.T) {
	const generic = "The translation could not be completed. Try again."

	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "should ask for a sign-in",
			err:  openai.ErrSignInRequired,
			want: "You need to sign in again. Open Account and connections to continue.",
		},
		{
			name: "should explain an account without plan usage",
			err:  openai.ErrPlanUsageOff,
			want: "This account can't be used for translations. Check it in Account and connections.",
		},
		{
			name: "should explain an account that is not allowed",
			err:  openai.ErrNotAllowed,
			want: "This account can't be used for translations. Check it in Account and connections.",
		},
		{
			name: "should explain the usage limit",
			err:  openai.ErrUsageLimit,
			want: "The usage limit of this account was reached. Check its plan usage and try again later.",
		},
		{
			name: "should explain an outage",
			err:  openai.ErrUnavailable,
			want: "The provider can't be reached right now. Try again in a moment.",
		},
		{
			name: "should explain an account without models",
			err:  openai.ErrNoModel,
			want: "The provider can't be reached right now. Try again in a moment.",
		},
		{
			name: "should explain a model list it cannot read",
			err:  openai.ErrUnreadableModels,
			want: "The provider can't be reached right now. Try again in a moment.",
		},
		{
			name: "should explain a refusal",
			err:  openai.ErrRefused,
			want: "The model declined to translate this text.",
		},
		{
			name: "should explain an incomplete result",
			err:  openai.ErrIncomplete,
			want: "The model stopped before the end, so the partial result was discarded. Try again.",
		},
		{
			name: "should explain a dropped connection",
			err:  openai.ErrInterrupted,
			want: "The connection dropped before the result was complete. Try again.",
		},
		{
			name: "should call a deadline a timeout even when the provider looks unavailable",
			err:  fmt.Errorf("%w: %w", openai.ErrUnavailable, context.DeadlineExceeded),
			want: "The provider took too long to answer. Try again.",
		},
		{
			name: "should give a generic message for a rejected request",
			err:  openai.ErrRequestRejected,
			want: generic,
		},
		{
			name: "should give a generic message for anything else",
			err:  errors.New("database is locked"),
			want: generic,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newTranslationHarness(chatGPTGenerator{responses: failingResponses{err: fmt.Errorf("asking: %w", tt.err)}}, true)

			_, err := h.service.Translate(t.Context(), translationRequest())

			require.EqualError(t, err, tt.want)
			require.Contains(t, h.logs.String(), "level=WARN")
			require.Contains(t, h.logs.String(), tt.err.Error())
		})
	}
}

func TestTranslationsService_Translate_ShouldExplainTextItCannotUse(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "should ask for text when there is none",
			text: " ",
			want: "There is no text to translate.",
		},
		{
			name: "should not show a blank result",
			text: sourceText,
			want: "The model returned no text. Try again.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newTranslationHarness(fakeGenerator{}, false)

			_, err := h.service.Translate(t.Context(), TranslationRequestDTO{Text: tt.text})

			require.EqualError(t, err, tt.want)
		})
	}
}

func TestTranslationDeltaDTO_ShouldKeepTheNamesTheFrontendReads(t *testing.T) {
	encoded, err := json.Marshal(TranslationDeltaDTO{
		RequestID: requestID001,
		Provider:  "ChatGPT",
		Model:     "Model A",
		Text:      "RESULT",
	})

	require.NoError(t, err)
	require.JSONEq(t, `{"requestId":"REQ001","provider":"ChatGPT","model":"Model A","text":"RESULT"}`, string(encoded))
}
