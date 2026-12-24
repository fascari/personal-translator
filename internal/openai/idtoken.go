package openai

import (
	"context"
	"crypto/subtle"
	"fmt"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

type (
	identity struct {
		subject string
		email   string
		name    string
	}

	idTokenVerifier struct {
		provider *oidc.Provider
		clientID string
		nonce    string
		subject  string
		now      func() time.Time
	}
)

func (v idTokenVerifier) verify(ctx context.Context, raw string) (identity, error) {
	if raw == "" {
		return identity{}, fmt.Errorf("%w: the token response has none", ErrInvalidIDToken)
	}
	idToken, err := v.provider.VerifierContext(ctx, &oidc.Config{
		ClientID: v.clientID,
		Now:      v.now,
	}).Verify(ctx, raw)
	if err != nil {
		return identity{}, fmt.Errorf("%w: %w", ErrInvalidIDToken, err)
	}

	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(v.nonce)) != 1 {
		return identity{}, fmt.Errorf("%w: nonce does not match this sign-in", ErrInvalidIDToken)
	}
	if idToken.Subject == "" {
		return identity{}, fmt.Errorf("%w: no subject", ErrInvalidIDToken)
	}
	if v.subject != "" && idToken.Subject != v.subject {
		return identity{}, ErrAccountMismatch
	}

	var claims struct {
		Email           string `json:"email"`
		Name            string `json:"name"`
		AuthorizedParty string `json:"azp"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return identity{}, fmt.Errorf("%w: reading claims: %w", ErrInvalidIDToken, err)
	}
	if len(idToken.Audience) > 1 && claims.AuthorizedParty != v.clientID {
		return identity{}, fmt.Errorf("%w: authorized party is not this client", ErrInvalidIDToken)
	}
	return identity{
		subject: idToken.Subject,
		email:   claims.Email,
		name:    claims.Name,
	}, nil
}
