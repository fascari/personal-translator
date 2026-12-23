package openai

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDocumentTransport_ShouldKeepTheBodyOutOfTheError(t *testing.T) {
	tests := []struct {
		name       string
		scenario   scenario
		wantAnswer string
	}{
		{
			name: "should describe a refused discovery",
			scenario: scenario{
				callbackClientID: clientID001,
				discoveryStatus:  http.StatusInternalServerError,
			},
			wantAnswer: `500 Internal Server Error: request id "req_001"`,
		},
		{
			name: "should describe refused keys",
			scenario: scenario{
				callbackClientID: clientID001,
				keysStatus:       http.StatusServiceUnavailable,
			},
			wantAnswer: `503 Service Unavailable request id "req_001"`,
		},
		{
			name: "should describe keys that are not JSON",
			scenario: scenario{
				callbackClientID: clientID001,
				keysBody:         leakedToken,
			},
			wantAnswer: `looking for beginning of value request id "req_001"`,
		},
		{
			name: "should describe keys of the wrong shape",
			scenario: scenario{
				callbackClientID: clientID001,
				keysBody:         `{"keys":"` + leakedToken + `"}`,
			},
			wantAnswer: `looking for beginning of value request id "req_001"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, tt.scenario)

			_, err := h.signIn()

			require.ErrorContains(t, err, tt.wantAnswer)
			require.NotContains(t, err.Error(), leakedToken)
			h.requireNothingSaved()
		})
	}
}
