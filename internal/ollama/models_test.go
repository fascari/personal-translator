package ollama

import (
	_ "embed"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

var (
	//go:embed testdata/tags.json
	tagsFile []byte
)

func TestClient_Models_ShouldListOnlyLocalModelsThatWrite(t *testing.T) {
	models, err := startClient(t, newFakeServer()).Models(t.Context())

	require.NoError(t, err)
	require.Equal(t, []Model{
		{
			Name:      "model-a:latest",
			IsDefault: true,
		},
		{Name: "model-b:latest"},
	}, models)
}

func TestClient_Models_ShouldFail(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr error
	}{
		{
			name:    "should report a list it cannot read",
			status:  http.StatusOK,
			body:    leaked,
			wantErr: ErrUnreadable,
		},
		{
			name:    "should not call a server without the endpoint one without models",
			status:  http.StatusNotFound,
			body:    leaked,
			wantErr: ErrUnreadable,
		},
		{
			name:    "should report a server that fails",
			status:  http.StatusInternalServerError,
			body:    `{"error":"` + leaked + `"}`,
			wantErr: ErrUnavailable,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newFakeServer()
			server.tagsStatus = tt.status
			server.tags = []byte(tt.body)

			_, err := startClient(t, server).Models(t.Context())

			require.ErrorIs(t, err, tt.wantErr)
			require.NotContains(t, err.Error(), leaked)
		})
	}
}
