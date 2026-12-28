package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/translate"
)

type (
	fakeModels struct {
		listed ModelsDTO
		err    error
	}
)

func (f fakeModels) Models(context.Context) (ModelsDTO, error) {
	return f.listed, f.err
}

func twoModels() ModelsDTO {
	return ModelsDTO{
		Models: []ModelDTO{
			{
				ID:   "model-a",
				Name: "Model A",
			},
			{
				ID:   "model-b",
				Name: "Model B",
			},
		},
		Selected: "model-a",
	}
}

func modelsServiceFor(connections connection.Store, source modelSource, logs *bytes.Buffer) *ModelsService {
	return NewModelsService(ModelsOptions{
		Connections: connections,
		Sources: map[connection.Provider]modelSource{
			"chatgpt": source,
			"ollama":  source,
		},
		Logger: slog.New(slog.NewTextHandler(logs, nil)),
		IsDevelopment: func() bool {
			return false
		},
	})
}

func TestModelsService_ShouldKeepAChoiceForEachConnection(t *testing.T) {
	connections := openConnections(t)
	require.NoError(t, connections.Save(t.Context(), ollamaConnection()))
	require.NoError(t, chatGPTRecords{store: connections}.Save(t.Context(), chatGPTAccount()))
	svc := modelsServiceFor(connections, fakeModels{listed: twoModels()}, &bytes.Buffer{})

	require.NoError(t, svc.Choose(t.Context(), "ollama", "model-b"))

	local, err := svc.List(t.Context(), "ollama")
	require.NoError(t, err)
	account, err := svc.List(t.Context(), "chatgpt")
	require.NoError(t, err)
	want := twoModels()
	require.Equal(t, want, account)
	want.Selected = "model-b"
	require.Equal(t, want, local)
}

func TestModelsService_List_ShouldShowTheDefaultWhenTheChoiceIsGone(t *testing.T) {
	connections := openConnections(t)
	require.NoError(t, connections.Save(t.Context(), ollamaConnection()))
	svc := modelsServiceFor(connections, fakeModels{listed: twoModels()}, &bytes.Buffer{})
	require.NoError(t, svc.Choose(t.Context(), "ollama", "model-removed"))

	got, err := svc.List(t.Context(), "ollama")

	require.NoError(t, err)
	require.Equal(t, twoModels(), got)
}

func TestModelsService_ShouldHideTheCauseOfAFailure(t *testing.T) {
	connections := openConnections(t)
	require.NoError(t, connections.Save(t.Context(), ollamaConnection()))
	var logs bytes.Buffer
	svc := modelsServiceFor(connections, fakeModels{err: errors.New("the server answered 502")}, &logs)

	_, listErr := svc.List(t.Context(), "ollama")
	_, unknownErr := svc.List(t.Context(), "other")
	chooseErr := svc.Choose(t.Context(), "chatgpt", "model-b")

	require.EqualError(t, listErr, "The models could not be read.")
	require.EqualError(t, unknownErr, "The models could not be read.")
	require.EqualError(t, chooseErr, "The model could not be changed. Try again.")
	require.Contains(t, logs.String(), "list models")
	require.Contains(t, logs.String(), "provider=ollama")
	require.NotContains(t, logs.String(), "502")
}

func TestComposeModels_ShouldAskTheProviderOfTheConnection(t *testing.T) {
	stack := newChatGPTStack(t, fakeChatGPTServer{status: http.StatusOK})
	access := runningOllama(t)
	require.NoError(t, access.connections.Save(t.Context(), ollamaConnection()))
	require.NoError(t, chatGPTRecords{store: access.connections}.Save(t.Context(), chatGPTAccount()))
	svc := composeModels(slog.New(slog.DiscardHandler), stack.responses, access)

	account, err := svc.List(t.Context(), "chatgpt")
	require.NoError(t, err)
	local, err := svc.List(t.Context(), "ollama")

	require.NoError(t, err)
	require.Equal(t, twoModels(), account)
	require.Equal(t, ModelsDTO{
		Models: []ModelDTO{
			{
				ID:   "Model A",
				Name: "Model A",
			},
			{
				ID:   "Model B",
				Name: "Model B",
			},
		},
		Selected: "Model A",
	}, local)
}

func TestChatGPTGenerator_ShouldSendTheChosenModel(t *testing.T) {
	server := &recordingServer{next: fakeChatGPTServer{
		status: http.StatusOK,
		body:   translationStream,
	}}

	got, err := newChatGPTGenerator(t, server).Generate(t.Context(), translate.Prompt{Model: "model-b"}, func(translate.Delta) {})

	require.NoError(t, err)
	require.Equal(t, translate.Result{
		Text:         resultText,
		Provider:     "ChatGPT",
		Model:        "Model B",
		PromptTokens: 42,
	}, got)
	require.Contains(t, server.received()[1].body, `"model":"model-b"`)
}

func TestModelsService_Choose_ShouldReportAChoiceThatIsNotSaved(t *testing.T) {
	db := openDatabase(t)
	access := ollamaIn(db, "")
	require.NoError(t, access.connections.Save(t.Context(), ollamaConnection()))
	_, err := db.ExecContext(t.Context(), `CREATE TRIGGER refuse BEFORE UPDATE ON connections BEGIN SELECT RAISE(ABORT, 'refused'); END`)
	require.NoError(t, err)
	svc := modelsServiceFor(access.connections, fakeModels{listed: twoModels()}, &bytes.Buffer{})

	err = svc.Choose(t.Context(), "ollama", "model-b")

	require.EqualError(t, err, "The model could not be changed. Try again.")
}

func TestOllamaAccess_Models_ShouldSendAnEmptyListWithoutModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"models":[]}`)
	}))
	t.Cleanup(server.Close)

	models, err := ollamaAt(t, server.URL).Models(t.Context())
	require.NoError(t, err)
	encoded, err := json.Marshal(models)

	require.NoError(t, err)
	require.JSONEq(t, `{"models":[],"selected":""}`, string(encoded))
}
