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
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/history"
	"github.com/fascari/personal-translator/internal/keychain/keychaintest"
	"github.com/fascari/personal-translator/internal/openai"
	"github.com/fascari/personal-translator/internal/profile"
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
	//go:embed testdata/translation_request.json
	translationBody string
	//go:embed testdata/refined_instructions.txt
	refinedInstructions string
)

type (
	fakeGenerator struct {
		provider string
		pieces   []string
		err      error
		models   *[]string
		prompts  *[]translate.Prompt
	}

	fakeChatGPTServer struct {
		status int
		body   []byte
	}

	chatGPTRequest struct {
		path string
		body string
	}

	recordingServer struct {
		next http.Handler

		mu       sync.Mutex
		requests []chatGPTRequest
	}

	stallingServer struct {
		stalledPath string
		onStall     func()
		dropped     chan struct{}
	}

	disconnectedServer struct{}

	chatGPTStack struct {
		generator chatGPTGenerator
		responses *openai.Responses
		accounts  *openai.Accounts
		secrets   *keychaintest.Memory
	}

	failingResponses struct {
		err error
	}

	translationHarness struct {
		service *TranslationsService
		logs    *bytes.Buffer
		emitted []TranslationDeltaDTO
		onEmit  func()
	}
)

func (f fakeGenerator) Generate(_ context.Context, p translate.Prompt, onDelta func(translate.Delta)) (translate.Result, error) {
	if f.models != nil {
		*f.models = append(*f.models, p.Model)
	}
	if f.prompts != nil {
		*f.prompts = append(*f.prompts, p)
	}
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
		_, _ = io.WriteString(w, `{"models":[{"slug":"model-a","display_name":"Model A","visibility":"list"},{"slug":"model-b","display_name":"Model B","visibility":"list"}]}`)
		return
	}
	w.WriteHeader(f.status)
	_, _ = w.Write(f.body)
}

func compactJSON(t *testing.T, document string) string {
	t.Helper()

	var compact bytes.Buffer
	require.NoError(t, json.Compact(&compact, []byte(document)))
	return compact.String()
}

func (s *recordingServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	s.requests = append(s.requests, chatGPTRequest{
		path: r.URL.Path,
		body: string(body),
	})
	s.mu.Unlock()
	s.next.ServeHTTP(w, r)
}

func (s *recordingServer) received() []chatGPTRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

func (s stallingServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != s.stalledPath {
		fakeChatGPTServer{status: http.StatusOK}.ServeHTTP(w, r)
		return
	}
	firstPiece, _, _ := bytes.Cut(translationStream, []byte("\n\n"))
	_, _ = w.Write(append(bytes.Clone(firstPiece), "\n\n"...))
	_ = http.NewResponseController(w).Flush()
	s.onStall()
	<-r.Context().Done()
	close(s.dropped)
}

func (disconnectedServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	issuer := "https://" + r.Host
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		_, _ = fmt.Fprintf(w, `{"issuer":%q,"token_endpoint":%q}`, issuer, issuer+"/token")
	case "/token":
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
	default:
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"detail":"SECRET"}`)
	}
}

func (f failingResponses) Stream(context.Context, openai.ResponseRequest, func(openai.ResponseDelta)) (openai.Response, error) {
	return openai.Response{}, f.err
}

func newTranslationHarness(generator translate.Generator, development bool) *translationHarness {
	h := &translationHarness{
		logs:   &bytes.Buffer{},
		onEmit: func() {},
	}
	h.service = NewTranslationsService(TranslationsOptions{
		Translator: translate.New(generator),
		Profiles:   profile.NewStore(nil, time.Now),
		History:    history.NewStore(nil, time.Now, historySwitch(false)),
		Emit: func(delta TranslationDeltaDTO) {
			h.emitted = append(h.emitted, delta)
			h.onEmit()
		},
		Logger: slog.New(slog.NewTextHandler(h.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		IsDevelopment: func() bool {
			return development
		},
	})
	return h
}

func newChatGPTGenerator(t *testing.T, server http.Handler) chatGPTGenerator {
	t.Helper()
	return newChatGPTStack(t, server).generator
}

func newChatGPTStack(t *testing.T, server http.Handler) chatGPTStack {
	t.Helper()

	secrets := keychaintest.NewMemory()
	require.NoError(t, secrets.Save("CONN001", credentialsFile))
	records := chatGPTRecords{store: openConnections(t)}
	account := chatGPTAccount()
	account.Metadata = []byte(`{"client_id":"oaiapp_001","sub":"user_001","plan_usage_enabled":true}`)
	require.NoError(t, records.Save(t.Context(), account))

	endpoint := httptest.NewTLSServer(server)
	t.Cleanup(endpoint.Close)
	accounts := openai.NewAccounts(records, chatGPTSecrets{Secrets: secrets})
	responses := openai.NewResponses(openai.ResponsesOptions{
		Session: openai.NewSession(openai.SessionOptions{
			Accounts:   accounts,
			Issuer:     endpoint.URL,
			HTTPClient: endpoint.Client(),
			Now: func() time.Time {
				return savedAt
			},
		}),
		BaseURL:    endpoint.URL + "/v1",
		HTTPClient: endpoint.Client(),
	})
	return chatGPTStack{
		accounts:  accounts,
		secrets:   secrets,
		responses: responses,
		generator: chatGPTGenerator{responses: responses},
	}
}

func translationRequest() TranslationRequestDTO {
	return TranslationRequestDTO{
		ID:             requestID001,
		Operation:      "translate",
		Tone:           "casual",
		SourceLanguage: "pt-BR",
		TargetLanguage: "en-US",
		ProfileID:      profile.NeutralID,
		Text:           sourceText,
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
			name: "should translate with Ollama",
			generator: func(t *testing.T) translate.Generator {
				t.Helper()
				return ollamaGenerator{access: runningOllama(t)}
			},
			provider: "Ollama",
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

			got := h.service.Translate(t.Context(), translationRequest())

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

	got := h.service.Translate(t.Context(), translationRequest())

	require.Nil(t, got.Failure)
	require.Empty(t, h.logs.String())
}

func TestTranslationsService_Translate_ShouldKeepAFailureOutOfTheLogAndTheUI(t *testing.T) {
	h := newTranslationHarness(newChatGPTGenerator(t, fakeChatGPTServer{
		status: http.StatusTooManyRequests,
		body:   []byte(`{"error":{"code":"subscription_sharing_usage_limit_exceeded","message":"SOURCE TEXT SECRET"}}`),
	}), true)

	got := h.service.Translate(t.Context(), translationRequest())

	require.Equal(t, TranslationDTO{
		Failure: &TranslationFailureDTO{
			Kind:    "usage_limit",
			Message: "The usage limit of this account was reached.",
		},
	}, got)
	require.Contains(t, h.logs.String(), "subscription_sharing_usage_limit_exceeded")
	require.Contains(t, h.logs.String(), "429")
	for _, private := range []string{sourceText, "SECRET"} {
		require.NotContains(t, h.logs.String(), private)
	}
}

func TestTranslationsService_Translate_ShouldLeadADisconnectedAccountToASignIn(t *testing.T) {
	stack := newChatGPTStack(t, disconnectedServer{})
	h := newTranslationHarness(stack.generator, true)
	connections := NewConnectionsService(ConnectionsOptions{
		Accounts: stack.accounts,
		Ollama:   fakeOllama{},
		Choice:   &fakeChoice{active: "chatgpt"},
		Logger:   slog.New(slog.DiscardHandler),
	})

	got := h.service.Translate(t.Context(), translationRequest())
	listed, err := connections.List(t.Context())

	require.Equal(t, TranslationDTO{
		Failure: &TranslationFailureDTO{
			Kind:    "sign_in_required",
			Message: "You need to sign in to translate.",
		},
	}, got)
	require.NoError(t, err)
	require.Equal(t, []ConnectionDTO{
		{
			ID:       "CONN001",
			Provider: "chatgpt",
			Label:    "ana@example.com",
			Status:   "needs_sign_in",
			Active:   true,
			ChatGPT:  &ChatGPTDTO{PlanUsage: "enabled"},
		},
	}, listed)
	_, err = stack.secrets.Fetch("CONN001")
	require.NoError(t, err)
	require.NotContains(t, h.logs.String(), "SECRET")
}

func TestTranslationDTO_ShouldKeepTheNamesTheFrontendReads(t *testing.T) {
	encoded, err := json.Marshal(TranslationDTO{
		Failure: &TranslationFailureDTO{
			Kind:    "usage_limit",
			Message: "The limit was reached.",
		},
	})

	require.NoError(t, err)
	require.JSONEq(t, `{"text":"","provider":"","model":"","historyId":0,"historyFailed":false,"cancelled":false,"failure":{"kind":"usage_limit","message":"The limit was reached."}}`, string(encoded))
}

func TestTranslationsService_Translate_ShouldKeepDiagnosticsOutOfAReleaseLog(t *testing.T) {
	h := newTranslationHarness(newChatGPTGenerator(t, fakeChatGPTServer{
		status: http.StatusTooManyRequests,
		body:   []byte(`{"error":{"code":"subscription_sharing_usage_limit_exceeded"}}`),
	}), false)

	got := h.service.Translate(t.Context(), translationRequest())

	require.NotNil(t, got.Failure)
	require.Contains(t, h.logs.String(), "The usage limit of this account was reached.")
	for _, diagnostic := range []string{"answered 429", "subscription_sharing", "request id"} {
		require.NotContains(t, h.logs.String(), diagnostic)
	}
}

func refinedRequest(shown TranslationDTO, instruction string) TranslationRequestDTO {
	request := translationRequest()
	request.Tone = "formal"
	request.Refinement = &RefinementDTO{
		HistoryID:   shown.HistoryID,
		Previous:    shown.Text,
		Instruction: instruction,
	}
	return request
}

func TestTranslationsService_Translate_ShouldRefineWithOneRequestAndNoEarlierTurn(t *testing.T) {
	h := newHistoryHarness(t, true)
	var prompts []translate.Prompt
	answer := func(text string) {
		h.translations.service.translator = translate.New(fakeGenerator{
			provider: "Provider B",
			pieces:   []string{text},
			prompts:  &prompts,
		})
	}
	answer("FIRST")
	first := h.translations.service.Translate(t.Context(), translationRequest())
	require.NoError(t, h.service.Rate(t.Context(), first.HistoryID, "liked"))
	want := h.list(t)
	answer("SECOND")
	second := h.translations.service.Translate(t.Context(), refinedRequest(first, "drop the hey"))
	answer("THIRD")
	prompts = nil

	third := h.translations.service.Translate(t.Context(), refinedRequest(second, "make it drier"))

	require.Equal(t, TranslationDTO{
		Text:     "THIRD",
		Provider: "Provider B",
		Model:    "Model A",

		HistoryID: first.HistoryID,
	}, third)
	require.Equal(t, []translate.Prompt{
		{
			Instructions: strings.TrimSuffix(refinedInstructions, "\n"),
			Input:        "<text_to_transform>\nSOURCE TEXT\n</text_to_transform>\n\n<previous_result>\nSECOND\n</previous_result>\n\n<refinement>\nmake it drier\n</refinement>",
		},
	}, prompts)
	want.Entries[0].Tone = "formal"
	want.Entries[0].Result = "THIRD"
	want.Entries[0].Rating = ""
	require.Equal(t, want, h.list(t))
	for _, private := range []string{"SECOND", "make it drier"} {
		require.NotContains(t, h.translations.logs.String(), private)
	}
}

func TestTranslationsService_Translate_ShouldKeepTheEntryWhenARefinementDoesNotFinish(t *testing.T) {
	tests := []struct {
		name        string
		cancel      bool
		instruction string
		want        TranslationDTO
	}{
		{
			name:        "should keep it when cancelled",
			cancel:      true,
			instruction: "shorter",
			want:        TranslationDTO{Cancelled: true},
		},
		{
			name:        "should keep it when the change is too long",
			instruction: strings.Repeat("a", 301),
			want: TranslationDTO{
				Failure: &TranslationFailureDTO{
					Kind:    "other",
					Message: "The change can have at most 300 characters.",
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHistoryHarness(t, true)
			shown := h.translations.service.Translate(t.Context(), translationRequest())
			require.NoError(t, h.service.Rate(t.Context(), shown.HistoryID, "liked"))
			want := h.list(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tt.cancel {
				h.translations.onEmit = cancel
			}

			got := h.translations.service.Translate(ctx, refinedRequest(shown, tt.instruction))

			require.Equal(t, tt.want, got)
			require.Equal(t, want, h.list(t))
		})
	}
}

func TestTranslationsService_Translate_ShouldExplainAFailure(t *testing.T) {
	const generic = "The request could not be completed. Try again."

	tests := []struct {
		name string
		err  error
		kind string
		want string
	}{
		{
			name: "should ask for a sign-in",
			err:  openai.ErrSignInRequired,
			kind: "sign_in_required",
			want: "You need to sign in to translate.",
		},
		{
			name: "should explain an account without plan usage",
			err:  openai.ErrPlanUsageOff,
			kind: "not_enabled",
			want: "This account is not enabled for translations yet.",
		},
		{
			name: "should explain an account that is not allowed",
			err:  openai.ErrNotAllowed,
			kind: "not_allowed",
			want: "This account can't be used for translations.",
		},
		{
			name: "should explain the usage limit",
			err:  openai.ErrUsageLimit,
			kind: "usage_limit",
			want: "The usage limit of this account was reached.",
		},
		{
			name: "should explain an outage",
			err:  openai.ErrUnavailable,
			kind: "other",
			want: "The provider can't be reached right now. Try again in a moment.",
		},
		{
			name: "should explain an account without models",
			err:  openai.ErrNoModel,
			kind: "other",
			want: "The provider can't be reached right now. Try again in a moment.",
		},
		{
			name: "should explain a model list it cannot read",
			err:  openai.ErrUnreadableModels,
			kind: "other",
			want: "The provider can't be reached right now. Try again in a moment.",
		},
		{
			name: "should explain a refusal",
			err:  openai.ErrRefused,
			kind: "other",
			want: "The model declined to work on this text.",
		},
		{
			name: "should explain an incomplete result",
			err:  openai.ErrIncomplete,
			kind: "other",
			want: "The model stopped before the end, so the partial result was discarded. Try again.",
		},
		{
			name: "should explain a dropped connection",
			err:  openai.ErrInterrupted,
			kind: "other",
			want: "The connection dropped before the result was complete. Try again.",
		},
		{
			name: "should call a deadline a timeout even when the provider looks unavailable",
			err:  fmt.Errorf("%w: %w", openai.ErrUnavailable, context.DeadlineExceeded),
			kind: "other",
			want: "The provider took too long to answer. Try again.",
		},
		{
			name: "should give a generic message for a rejected request",
			err:  openai.ErrRequestRejected,
			kind: "other",
			want: generic,
		},
		{
			name: "should give a generic message for anything else",
			err:  errors.New("database is locked"),
			kind: "other",
			want: generic,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newTranslationHarness(chatGPTGenerator{responses: failingResponses{err: fmt.Errorf("asking: %w", tt.err)}}, true)

			got := h.service.Translate(t.Context(), translationRequest())

			require.Equal(t, TranslationDTO{
				Failure: &TranslationFailureDTO{
					Kind:    tt.kind,
					Message: tt.want,
				},
			}, got)
			require.Contains(t, h.logs.String(), "level=WARN")
			require.Contains(t, h.logs.String(), tt.err.Error())
		})
	}
}

func TestTranslationsService_Translate_ShouldStopQuietlyWhenCancelled(t *testing.T) {
	modelList := chatGPTRequest{path: "/v1/models"}
	generation := chatGPTRequest{
		path: "/v1/responses",
		body: compactJSON(t, translationBody),
	}
	firstPiece := TranslationDeltaDTO{
		RequestID: requestID001,
		Provider:  "ChatGPT",
		Model:     "Model A",
		Text:      "RESULT ",
	}

	tests := []struct {
		name          string
		stalledPath   string
		cancelOnStall bool
		wantRequests  []chatGPTRequest
		wantEmitted   []TranslationDeltaDTO
	}{
		{
			name:         "should discard the partial result when the stream is cancelled",
			stalledPath:  "/v1/responses",
			wantRequests: []chatGPTRequest{modelList, generation},
			wantEmitted:  []TranslationDeltaDTO{firstPiece},
		},
		{
			name:          "should not ask for a translation when the model list is cancelled",
			stalledPath:   "/v1/models",
			cancelOnStall: true,
			wantRequests:  []chatGPTRequest{modelList},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			stalling := stallingServer{
				stalledPath: tt.stalledPath,
				onStall:     func() {},
				dropped:     make(chan struct{}),
			}
			if tt.cancelOnStall {
				stalling.onStall = cancel
			}
			server := &recordingServer{next: stalling}
			h := newTranslationHarness(newChatGPTGenerator(t, server), true)
			h.onEmit = cancel

			got := h.service.Translate(ctx, translationRequest())

			require.Equal(t, TranslationDTO{Cancelled: true}, got)
			require.Empty(t, h.logs.String())
			require.Equal(t, tt.wantEmitted, h.emitted)
			select {
			case <-stalling.dropped:
			case <-time.After(5 * time.Second):
				require.Fail(t, "the request to the provider is still open")
			}
			require.Equal(t, tt.wantRequests, server.received())
		})
	}
}

func TestTranslationsService_Translate_ShouldDiscardAResultThatEndsAfterTheCancel(t *testing.T) {
	h := newTranslationHarness(fakeGenerator{pieces: []string{resultText}}, true)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	h.onEmit = cancel

	got := h.service.Translate(ctx, translationRequest())

	require.Equal(t, TranslationDTO{Cancelled: true}, got)
	require.Empty(t, h.logs.String())
}

func TestTranslationsService_Translate_ShouldSendTheSameRequestAgain(t *testing.T) {
	server := &recordingServer{next: fakeChatGPTServer{
		status: http.StatusOK,
		body:   translationStream,
	}}
	h := newTranslationHarness(newChatGPTGenerator(t, server), true)
	again := translationRequest()
	again.ID = "REQ002"

	first := h.service.Translate(t.Context(), translationRequest())
	second := h.service.Translate(t.Context(), again)

	require.Equal(t, resultText, first.Text)
	require.Equal(t, first, second)
	modelList := chatGPTRequest{path: "/v1/models"}
	generation := chatGPTRequest{
		path: "/v1/responses",
		body: compactJSON(t, translationBody),
	}
	require.Equal(t, []chatGPTRequest{modelList, generation, modelList, generation}, server.received())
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
			want: "There is no text to work on.",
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
			request := translationRequest()
			request.Text = tt.text

			got := h.service.Translate(t.Context(), request)

			require.Equal(t, TranslationDTO{
				Failure: &TranslationFailureDTO{
					Kind:    "other",
					Message: tt.want,
				},
			}, got)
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
	require.JSONEq(t, `{"requestId":"REQ001","provider":"ChatGPT","model":"Model A","text":"RESULT","attempt":0}`, string(encoded))
}

func TestTranslationsService_Translate_ShouldSendTheWholeRequestAndProfile(t *testing.T) {
	db := openDatabase(t)
	profiles := profile.NewStore(db, time.Now)
	voice, err := profiles.Create(t.Context(), profile.Profile{
		Name:         "Ana",
		Instructions: "PROFILE INSTRUCTIONS",
		Audience:     "PROFILE AUDIENCE",
		Formality:    "PROFILE FORMALITY",
		Terms: []profile.Term{
			{
				Text:        "TERM",
				Translation: "TRANSLATION",
			},
		},
		Examples: []profile.Example{
			{
				Source: "EXAMPLE SOURCE",
				Result: "EXAMPLE RESULT",
			},
		},
	})
	require.NoError(t, err)
	var prompts []translate.Prompt
	h := newTranslationHarness(fakeGenerator{
		pieces:  []string{resultText},
		prompts: &prompts,
	}, true)
	h.service.profiles = profiles
	request := translationRequest()
	request.ProfileID = voice.ID
	request.Tone = "formal"

	translated := h.service.Translate(t.Context(), request)
	request.Operation = "improve"
	improved := h.service.Translate(t.Context(), request)

	require.Nil(t, translated.Failure)
	require.Nil(t, improved.Failure)
	require.Len(t, prompts, 2)
	for _, want := range []string{
		"translate Brazilian Portuguese into American English",
		"Formal, as in a letter",
		"PROFILE INSTRUCTIONS",
		"Audience: PROFILE AUDIENCE",
		"Formality: PROFILE FORMALITY",
		`Write "TERM" as "TRANSLATION"`,
		"<source>EXAMPLE SOURCE</source>",
		"<result>EXAMPLE RESULT</result>",
	} {
		require.Contains(t, prompts[0].Instructions, want)
	}
	require.Contains(t, prompts[1].Instructions, "Return only the improved text.")
	require.NotContains(t, h.logs.String(), "PROFILE")
}

func TestTranslationsService_Translate_ShouldNotReplaceAProfileThatIsGone(t *testing.T) {
	h := newTranslationHarness(fakeGenerator{pieces: []string{resultText}}, true)
	h.service.profiles = profile.NewStore(openDatabase(t), time.Now)
	request := translationRequest()
	request.ProfileID = "PROFILE001"

	got := h.service.Translate(t.Context(), request)

	require.Equal(t, TranslationDTO{
		Failure: &TranslationFailureDTO{
			Kind:    "other",
			Message: "This profile no longer exists. Choose another one.",
		},
	}, got)
	require.Empty(t, h.emitted)
}
