package openai

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResponses_Stream_ShouldStopWithoutAUsableModel(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr error
	}{
		{
			name:    "should report a list with no visible model",
			status:  http.StatusOK,
			body:    `{"models":[{"slug":"model-hidden","display_name":"Hidden","visibility":"hide"}]}`,
			wantErr: ErrNoModel,
		},
		{
			name:    "should report a list it cannot decode",
			status:  http.StatusOK,
			body:    `SECRET-VALUE`,
			wantErr: ErrUnreadableModels,
		},
		{
			name:    "should read the code of a structured error",
			status:  http.StatusTooManyRequests,
			body:    `{"error":{"code":"subscription_sharing_usage_limit_exceeded","message":"SECRET-VALUE"}}`,
			wantErr: ErrUsageLimit,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newFakeResponses(t)
			fake.modelsStatus = tt.status
			fake.modelsBody = tt.body

			_, err := fake.client(t).Stream(t.Context(), translationRequest(), ignoreDelta)

			require.ErrorIs(t, err, tt.wantErr)
			require.ErrorContains(t, err, requestID001)
			require.NotContains(t, err.Error(), leakedToken)
			require.Len(t, fake.requests(), 1)
		})
	}
}

func TestResponses_Stream_ShouldNameAModelWithoutADisplayNameByItsSlug(t *testing.T) {
	fake := newFakeResponses(t)
	fake.modelsBody = `{"models":[{"slug":"model-c","visibility":"list"}]}`

	got, err := fake.client(t).Stream(t.Context(), translationRequest(), ignoreDelta)

	require.NoError(t, err)
	require.Equal(t, "model-c", got.Model)
}

func TestResponses_Stream_ShouldPreferAnInexpensiveModel(t *testing.T) {
	tests := []struct {
		name   string
		models string
		want   string
	}{
		{
			name:   "should take the first Luna before a Terra listed earlier",
			models: `{"slug":"gpt-6.3-astra","visibility":"list"},{"slug":"gpt-6.1-terra","visibility":"list"},{"slug":"gpt-6-luna","visibility":"list"},{"slug":"gpt-5.6-luna","visibility":"list"}`,
			want:   "gpt-6-luna",
		},
		{
			name:   "should take Terra when Luna is hidden",
			models: `{"slug":"gpt-6-luna","visibility":"hide"},{"slug":"gpt-6.3-astra","visibility":"list"},{"slug":"gpt-6.1-terra","visibility":"list"}`,
			want:   "gpt-6.1-terra",
		},
		{
			name:   "should take the first listed model when neither exists",
			models: `{"slug":"gpt-6.3-astra","visibility":"list"},{"slug":"gpt-6.2-sol","visibility":"list"}`,
			want:   "gpt-6.3-astra",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newFakeResponses(t)
			fake.modelsBody = `{"models":[` + tt.models + `]}`

			got, err := fake.client(t).Stream(t.Context(), translationRequest(), ignoreDelta)

			require.NoError(t, err)
			require.Equal(t, tt.want, got.Model)
			require.Contains(t, fake.requests()[1].body, `"model":"`+tt.want+`"`)
		})
	}
}

func TestResponses_Models_ShouldListWhatTheUserMayChoose(t *testing.T) {
	fake := newFakeResponses(t)
	fake.modelsBody = responseFile(t, "models_unnamed.json")

	got, err := fake.client(t).Models(t.Context())

	require.NoError(t, err)
	require.Equal(t, []Model{
		{
			Slug: "gpt-6.3-astra",
			Name: "GPT Astra",
		},
		{
			Slug:      "gpt-6-luna",
			Name:      "gpt-6-luna",
			IsDefault: true,
		},
	}, got)
	require.Len(t, fake.requests(), 1)
}

func TestResponses_Models_ShouldRenewARejectedToken(t *testing.T) {
	fake := newFakeResponses(t)
	fake.rejectedAt = "/v1/models"
	fake.rejectedTokens = []string{accessToken001}
	h, _ := newSignedIn(t, newRegistration())

	got, err := fake.clientOf(h).Models(t.Context())

	require.NoError(t, err)
	require.Equal(t, []Model{
		{
			Slug:      "model-a",
			Name:      "Model A",
			IsDefault: true,
		},
		{
			Slug: "model-b",
			Name: "Model B",
		},
	}, got)
	require.Equal(t, []string{
		"/v1/models Bearer " + accessToken001,
		"/v1/models Bearer access_002",
	}, fake.calls())
}

func TestResponses_Stream_ShouldUseTheChosenModelWhileItIsListed(t *testing.T) {
	tests := []struct {
		name     string
		model    string
		wantSlug string
		wantName string
	}{
		{
			name:     "should use the chosen model",
			model:    "model-b",
			wantSlug: "model-b",
			wantName: "Model B",
		},
		{
			name:     "should return to the default when the model is hidden",
			model:    "model-hidden",
			wantSlug: "model-a",
			wantName: "Model A",
		},
		{
			name:     "should return to the default when the model is gone",
			model:    "model-retired",
			wantSlug: "model-a",
			wantName: "Model A",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newFakeResponses(t)
			req := translationRequest()
			req.Model = tt.model

			got, err := fake.client(t).Stream(t.Context(), req, ignoreDelta)

			require.NoError(t, err)
			require.Equal(t, Response{
				Text:        "Hey there",
				Model:       tt.wantName,
				InputTokens: 42,
			}, got)
			require.Contains(t, fake.requests()[1].body, `"model":"`+tt.wantSlug+`"`)
		})
	}
}

func TestResponses_Stream_ShouldNotReplaceAnExactModel(t *testing.T) {
	fake := newFakeResponses(t)
	req := translationRequest()
	req.Model = "model-retired"
	req.ExactModel = true

	_, err := fake.client(t).Stream(t.Context(), req, ignoreDelta)

	require.ErrorIs(t, err, ErrModelGone)
	require.Equal(t, []string{"/v1/models Bearer " + accessToken001}, fake.calls())
}
