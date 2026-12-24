package openai

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const (
	dynamicClientID = "dynamic_agent_client"
	resource        = "https://api.openai.com/v1"
	planUsageScope  = "chatgpt.tokens.use.direct"
	requestedScopes = "openid profile email offline_access resource.invoke " + planUsageScope
)

type (
	authorization struct {
		provider    *oidc.Provider
		server      tokenServer
		saved       savedAccount
		redirectURI string
		state       string
		nonce       string
		verifier    string
	}

	authorizeHints struct {
		hostID     string
		agentName  string
		idToken    string
		askConsent bool
	}
)

func (z authorization) url(hints authorizeHints) string {
	opts := []oauth2.AuthCodeOption{
		oauth2.S256ChallengeOption(z.verifier),
		oidc.Nonce(z.nonce),
		oauth2.SetAuthURLParam("ext_agent_host_id", hints.hostID),
		oauth2.SetAuthURLParam("resource", resource),
	}

	if hints.askConsent {
		opts = append(opts, oauth2.SetAuthURLParam("prompt", "consent"))
	}
	if z.saved.isEmpty() {
		opts = append(opts, oauth2.SetAuthURLParam("agent_name_hint", hints.agentName))
		return z.config(dynamicClientID).AuthCodeURL(z.state, opts...)
	}

	if hints.idToken != "" {
		opts = append(opts, oauth2.SetAuthURLParam("id_token_hint", hints.idToken))
	}
	if email := z.saved.metadata.Email; email != "" {
		opts = append(opts, oauth2.SetAuthURLParam("login_hint", email))
	}
	return z.config(z.saved.metadata.ClientID).AuthCodeURL(z.state, opts...)
}

func (z authorization) redeem(ctx context.Context, callback url.Values) (grant, error) {
	switch code := callback.Get("error"); code {
	case "":
	case "access_denied":
		return grant{}, ErrAccessDenied
	default:
		return grant{}, fmt.Errorf("%w: %q", ErrAuthorizationFailed, code)
	}

	clientID, err := z.clientID(callback.Get("client_id"))
	if err != nil {
		return grant{}, err
	}
	code := callback.Get("code")
	if code == "" {
		return grant{}, fmt.Errorf("%w: the callback has no code", ErrAuthorizationFailed)
	}

	token, err := z.exchange(ctx, clientID, code)
	if err != nil {
		return grant{}, err
	}
	now := z.server.now()
	expiresAt, err := tokenExpiry(now, token.ExpiresIn)
	if err != nil {
		return grant{}, err
	}
	rawIDToken, _ := token.Extra("id_token").(string)
	id, err := idTokenVerifier{
		provider: z.provider,
		clientID: clientID,
		nonce:    z.nonce,
		subject:  z.saved.metadata.Subject,
		now:      z.server.now,
	}.verify(ctx, rawIDToken)
	if errors.Is(err, ErrAccountMismatch) && token.RefreshToken != "" {
		if revokeErr := z.server.revoke(ctx, clientID, token.RefreshToken); revokeErr != nil {
			return grant{}, fmt.Errorf("%w, and its session may still be open: %w", err, revokeErr)
		}
	}
	if err != nil {
		return grant{}, err
	}

	scope, _ := token.Extra("scope").(string)
	return grant{
		email: id.email,
		name:  id.name,
		credentials: credentials{
			ClientID:          clientID,
			Subject:           id.subject,
			Identity:          rawIDToken,
			Access:            token.AccessToken,
			Refresh:           token.RefreshToken,
			Type:              token.Type(),
			Scopes:            strings.Fields(scope),
			ExpiresAt:         expiresAt,
			EarliestRefreshAt: earliestRefresh(token.Extra("earliest_refresh_at"), now, expiresAt),
			SavedAt:           now.UTC(),
		},
	}, nil
}

func (z authorization) config(clientID string) *oauth2.Config {
	endpoint := z.provider.Endpoint()
	endpoint.AuthStyle = oauth2.AuthStyleInParams
	return &oauth2.Config{
		ClientID:    clientID,
		Endpoint:    endpoint,
		RedirectURL: z.redirectURI,
		Scopes:      strings.Fields(requestedScopes),
	}
}

func (z authorization) clientID(returned string) (string, error) {
	if z.saved.isEmpty() {
		if returned == "" || returned == dynamicClientID {
			return "", ErrRegistrationIncomplete
		}
		return returned, nil
	}

	saved := z.saved.metadata.ClientID
	if returned != "" && returned != saved {
		return "", ErrClientMismatch
	}
	return saved, nil
}

func (z authorization) exchange(ctx context.Context, clientID string, code string) (*oauth2.Token, error) {
	token, err := z.config(clientID).Exchange(
		ctx,
		code,
		oauth2.VerifierOption(z.verifier),
		oauth2.SetAuthURLParam("resource", resource),
	)
	if err != nil {
		return nil, fmt.Errorf("exchanging code: %w", withoutBody(err))
	}
	return token, nil
}

// withoutBody keeps only errors known to be free of the token response,
// because the text of the others can quote it.
func withoutBody(err error) error {
	if refused, ok := errors.AsType[*oauth2.RetrieveError](err); ok {
		answer := ResponseError{
			Status:    refused.Response.StatusCode,
			Code:      refused.ErrorCode,
			RequestID: refused.Response.Header.Get("x-request-id"),
		}
		if refused.ErrorCode == "invalid_grant" {
			return fmt.Errorf("%w: %w", ErrCodeRejected, answer)
		}
		return answer
	}
	if transport, ok := errors.AsType[*url.Error](err); ok {
		return transport
	}
	return ErrInvalidTokenResponse
}
