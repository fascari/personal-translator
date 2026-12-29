package ollama

import (
	"context"
	_ "embed"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var (
	//go:embed testdata/chat_request.json
	chatRequestFile string
	//go:embed testdata/chat_done.ndjson
	chatDone []byte
	//go:embed testdata/chat_error.ndjson
	chatError []byte
	//go:embed testdata/chat_dropped.ndjson
	chatDropped []byte
	//go:embed testdata/chat_garbled.ndjson
	chatGarbled []byte
	//go:embed testdata/chat_length.ndjson
	chatLength []byte
)

type (
	stallingServer struct {
		next    *fakeServer
		dropped chan struct{}
	}
)

func (s stallingServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.next.ServeHTTP(w, r)
	if r.URL.Path != "/api/chat" {
		return
	}
	_ = http.NewResponseController(w).Flush()
	<-r.Context().Done()
	close(s.dropped)
}

func chatRequest() ChatRequest {
	return ChatRequest{
		Instructions: "INSTRUCTIONS",
		Input:        "SOURCE TEXT",
	}
}

func ignoreDelta(ChatDelta) {
}

func TestClient_Stream_ShouldStreamTheAnswerOfTheFirstLocalModel(t *testing.T) {
	server := newFakeServer()
	var deltas []ChatDelta

	got, err := startClient(t, server).Stream(t.Context(), chatRequest(), func(d ChatDelta) {
		deltas = append(deltas, d)
	})

	require.NoError(t, err)
	require.Equal(t, ChatResponse{
		Text:         "RESULT TEXT",
		Model:        "model-a:latest",
		PromptTokens: 42,
	}, got)
	require.Equal(t, []ChatDelta{
		{
			Model: "model-a:latest",
			Text:  "RESULT ",
		},
		{
			Model: "model-a:latest",
			Text:  "TEXT",
		},
	}, deltas)
	received := server.requests()
	require.Len(t, received, 2)
	require.Equal(t, request{
		method: http.MethodGet,
		path:   "/api/tags",
	}, received[0])
	require.Equal(t, http.MethodPost+" /api/chat", received[1].method+" "+received[1].path)
	require.JSONEq(t, chatRequestFile, received[1].body)
}

func TestClient_Stream_ShouldFail(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    []byte
		wantErr error
	}{
		{
			name:    "should report an error object in the stream",
			status:  http.StatusOK,
			body:    chatError,
			wantErr: ErrFailed,
		},
		{
			name:    "should report a stream that ends early",
			status:  http.StatusOK,
			body:    chatDropped,
			wantErr: ErrInterrupted,
		},
		{
			name:    "should report a line it cannot read",
			status:  http.StatusOK,
			body:    chatGarbled,
			wantErr: ErrInterrupted,
		},
		{
			name:    "should report an answer cut by its length",
			status:  http.StatusOK,
			body:    chatLength,
			wantErr: ErrIncomplete,
		},
		{
			name:    "should report a missing model",
			status:  http.StatusNotFound,
			body:    []byte(`{"error":"SECRET-VALUE"}`),
			wantErr: ErrNoModel,
		},
		{
			name:    "should report text the model cannot take",
			status:  http.StatusBadRequest,
			body:    []byte(`{"error":"SECRET-VALUE"}`),
			wantErr: ErrRequestRejected,
		},
		{
			name:    "should not blame the text for a refused request",
			status:  http.StatusForbidden,
			body:    []byte(`{"error":"SECRET-VALUE"}`),
			wantErr: ErrUnavailable,
		},
		{
			name:    "should report a full queue",
			status:  http.StatusServiceUnavailable,
			body:    []byte(`{"error":"SECRET-VALUE"}`),
			wantErr: ErrUnavailable,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newFakeServer()
			server.chatStatus = tt.status
			server.chat = tt.body

			got, err := startClient(t, server).Stream(t.Context(), chatRequest(), ignoreDelta)

			require.ErrorIs(t, err, tt.wantErr)
			require.Empty(t, got)
			require.NotContains(t, err.Error(), leaked)
			require.NotContains(t, err.Error(), "invalid character")
		})
	}
}

func TestClient_Stream_ShouldNotSendTextWithoutALocalModel(t *testing.T) {
	tests := []struct {
		name string
		tags string
	}{
		{
			name: "should stop at an empty list",
			tags: `{"models":[]}`,
		},
		{
			name: "should stop at a list of cloud models",
			tags: `{"models":[{"name":"cloud-a:cloud","remote_host":"https://ollama.com:443"},{"name":"cloud-b:cloud","remote_model":"cloud-b"}]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newFakeServer()
			server.tags = []byte(tt.tags)

			_, err := startClient(t, server).Stream(t.Context(), chatRequest(), ignoreDelta)

			require.ErrorIs(t, err, ErrNoModel)
			require.Equal(t, []request{
				{
					method: http.MethodGet,
					path:   "/api/tags",
				},
			}, server.requests())
		})
	}
}

func TestClient_Stream_ShouldSayThatNothingIsRunning(t *testing.T) {
	_, err := stoppedClient(t).Stream(t.Context(), chatRequest(), ignoreDelta)

	require.ErrorIs(t, err, ErrNotRunning)
}

func TestClient_Stream_ShouldStopTheServerWhenCancelled(t *testing.T) {
	server := newFakeServer()
	server.chat = chatDropped
	stalling := stallingServer{
		next:    server,
		dropped: make(chan struct{}),
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	_, err := startClient(t, stalling).Stream(ctx, chatRequest(), func(ChatDelta) {
		cancel()
	})

	require.ErrorIs(t, err, context.Canceled)
	select {
	case <-stalling.dropped:
	case <-time.After(5 * time.Second):
		require.Fail(t, "the request is still open")
	}
}

func TestClient_Stream_ShouldTimeOut(t *testing.T) {
	server := newFakeServer()
	server.chat = chatDropped
	client := startClient(t, stallingServer{
		next:    server,
		dropped: make(chan struct{}),
	})
	client.chatTimeout = 200 * time.Millisecond

	_, err := client.Stream(t.Context(), chatRequest(), ignoreDelta)

	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestClient_Stream_ShouldUseTheChosenModelWhileItIsLocal(t *testing.T) {
	tests := []struct {
		name  string
		model string
		want  string
	}{
		{
			name:  "should use the chosen model",
			model: "model-b:latest",
			want:  "model-b:latest",
		},
		{
			name:  "should return to the default when the model was removed",
			model: "model-c:latest",
			want:  "model-a:latest",
		},
		{
			name:  "should never use a cloud model",
			model: "cloud-a:cloud",
			want:  "model-a:latest",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newFakeServer()
			req := chatRequest()
			req.Model = tt.model

			got, err := startClient(t, server).Stream(t.Context(), req, ignoreDelta)

			require.NoError(t, err)
			require.Equal(t, ChatResponse{
				Text:         "RESULT TEXT",
				Model:        tt.want,
				PromptTokens: 42,
			}, got)
			require.Contains(t, server.requests()[1].body, `"model":"`+tt.want+`"`)
		})
	}
}

func TestClient_Stream_ShouldNotReplaceAnExactModel(t *testing.T) {
	server := newFakeServer()
	req := chatRequest()
	req.Model = "model-c:latest"
	req.ExactModel = true

	_, err := startClient(t, server).Stream(t.Context(), req, ignoreDelta)

	require.ErrorIs(t, err, ErrModelGone)
	require.Equal(t, []request{
		{
			method: http.MethodGet,
			path:   "/api/tags",
		},
	}, server.requests())
}

func TestClient_Stream_ShouldNameTheDefaultModelThatFailed(t *testing.T) {
	server := newFakeServer()
	server.chat = chatError

	_, err := startClient(t, server).Stream(t.Context(), chatRequest(), ignoreDelta)

	require.Equal(t, AskError{
		Model: "model-a:latest",
		Err:   ErrFailed,
	}, err)
}
