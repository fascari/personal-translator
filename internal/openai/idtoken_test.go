package openai

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIDTokenVerifier_ShouldRejectATokenNotMeantForThisSignIn(t *testing.T) {
	tests := []struct {
		name     string
		scenario scenario
	}{
		{
			name: "should reject an ID token with another attempt's nonce",
			scenario: scenario{
				callbackClientID: clientID001,
				nonce:            "forged",
			},
		},
		{
			name: "should reject an ID token for another audience",
			scenario: scenario{
				callbackClientID: clientID001,
				audience:         clientID002,
			},
		},
		{
			name: "should reject an ID token from another issuer",
			scenario: scenario{
				callbackClientID: clientID001,
				issuer:           "https://issuer.example.com",
			},
		},
		{
			name: "should reject several audiences without an authorized party",
			scenario: scenario{
				callbackClientID: clientID001,
				extraAudience:    clientID002,
			},
		},
		{
			name: "should reject several audiences authorized for another client",
			scenario: scenario{
				callbackClientID: clientID001,
				extraAudience:    clientID002,
				authorizedParty:  clientID002,
			},
		},
		{
			name: "should reject an expired ID token",
			scenario: scenario{
				callbackClientID: clientID001,
				expired:          true,
			},
		},
		{
			name: "should reject an ID token signed with an unpublished key",
			scenario: scenario{
				callbackClientID: clientID001,
				foreignKey:       true,
			},
		},
		{
			name: "should reject an ID token with no subject",
			scenario: scenario{
				callbackClientID: clientID001,
				noSubject:        true,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, tt.scenario)

			_, err := h.signIn()

			require.ErrorIs(t, err, ErrInvalidIDToken)
			require.Len(t, h.fake.requests(), 1)
			h.requireNothingSaved()
		})
	}
}
