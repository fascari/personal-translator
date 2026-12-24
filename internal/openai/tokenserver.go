package openai

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

const (
	maxTokenLifetime = 24 * time.Hour
	refreshTimeout   = 20 * time.Second
	revokeTimeout    = 20 * time.Second
	revokeAttempts   = 3
	revokeBackoff    = 500 * time.Millisecond

	refreshTokenParam = "refresh_token"
)

type (
	tokenServer struct {
		issuer     string
		httpClient *http.Client
		now        func() time.Time
		backoff    time.Duration
	}

	tokenEndpoints struct {
		Token      string `json:"token_endpoint"`
		Revocation string `json:"revocation_endpoint"`
	}
)

func newAuthClient(base *http.Client) *http.Client {
	client := http.Client{Timeout: httpTimeout}
	if base != nil {
		client = *base
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	client.Transport = documentTransport{next: cmp.Or(client.Transport, http.DefaultTransport)}
	return &client
}

func (s tokenServer) refresh(ctx context.Context, creds credentials) (credentials, error) {
	ctx, cancel := context.WithTimeout(ctx, refreshTimeout)
	defer cancel()

	endpoints, err := s.endpoints(ctx)
	if err != nil {
		return credentials{}, fmt.Errorf("refreshing the tokens: %w", err)
	}
	body, err := s.post(ctx, endpoints.Token, url.Values{
		"grant_type":      {refreshTokenParam},
		"client_id":       {creds.ClientID},
		refreshTokenParam: {creds.Refresh},
		"resource":        {resource},
	})
	if err != nil {
		return credentials{}, fmt.Errorf("refreshing the tokens: %w", err)
	}
	next, err := s.renewed(creds, body)
	if err != nil {
		return credentials{}, fmt.Errorf("refreshing the tokens: %w: %w", ErrUnavailable, err)
	}
	return next, nil
}

func (s tokenServer) renewed(creds credentials, body []byte) (credentials, error) {
	var token struct {
		Access          string `json:"access_token"`
		Refresh         string `json:"refresh_token"`
		Type            string `json:"token_type"`
		ExpiresIn       int64  `json:"expires_in"`
		Scope           string `json:"scope"`
		EarliestRefresh any    `json:"earliest_refresh_at"`
	}
	if json.Unmarshal(body, &token) != nil || token.Access == "" {
		return credentials{}, ErrInvalidTokenResponse
	}
	now := s.now()
	expiresAt, err := tokenExpiry(now, token.ExpiresIn)
	if err != nil {
		return credentials{}, err
	}

	creds.Access = token.Access
	creds.Refresh = cmp.Or(token.Refresh, creds.Refresh)
	creds.Type = cmp.Or(token.Type, creds.Type)
	if token.Scope != "" {
		creds.Scopes = strings.Fields(token.Scope)
	}
	creds.ExpiresAt = expiresAt
	creds.EarliestRefreshAt = earliestRefresh(token.EarliestRefresh, now, expiresAt)
	creds.SavedAt = now.UTC()
	return creds, nil
}

func (s tokenServer) revoke(ctx context.Context, clientID string, refreshToken string) error {
	ctx, cancel := context.WithTimeout(ctx, revokeTimeout)
	defer cancel()

	form := url.Values{
		"token":           {refreshToken},
		"token_type_hint": {refreshTokenParam},
		"client_id":       {clientID},
	}
	backoff := s.backoff
	for attempt := 1; ; attempt++ {
		err := s.revokeOnce(ctx, form)
		if err == nil {
			return nil
		}
		if attempt == revokeAttempts || !errors.Is(err, ErrUnavailable) {
			return fmt.Errorf("revoking the session: %w", err)
		}
		select {
		case <-time.After(backoff):
			backoff *= 2
		case <-ctx.Done():
			return fmt.Errorf("revoking the session: %w: %w", context.Cause(ctx), err)
		}
	}
}

func (s tokenServer) revokeOnce(ctx context.Context, form url.Values) error {
	endpoints, err := s.endpoints(ctx)
	if err != nil {
		return err
	}
	if endpoints.Revocation == "" {
		return errNoRevocation
	}
	_, err = s.post(ctx, endpoints.Revocation, form)
	return err
}

func (s tokenServer) endpoints(ctx context.Context) (tokenEndpoints, error) {
	provider, err := oidc.NewProvider(oidc.ClientContext(ctx, s.httpClient), s.issuer)
	if err != nil {
		return tokenEndpoints{}, fmt.Errorf("discovering %s: %w: %w", s.issuer, ErrUnavailable, err)
	}
	var endpoints tokenEndpoints
	if err := provider.Claims(&endpoints); err != nil {
		return tokenEndpoints{}, fmt.Errorf("reading the endpoints of %s: %w", s.issuer, err)
	}
	return endpoints, nil
}

func (s tokenServer) post(ctx context.Context, endpoint string, form url.Values) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDocumentSize))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if resp.StatusCode != http.StatusOK {
		failure := newResponseError(resp)
		failure.Code = errorCode(body)
		return nil, fmt.Errorf("%w: %w", failure.tokenClass(), failure)
	}
	return body, nil
}

func tokenExpiry(now time.Time, expiresIn int64) (time.Time, error) {
	if expiresIn <= 0 || expiresIn > int64(maxTokenLifetime/time.Second) {
		return time.Time{}, fmt.Errorf("%w: expires_in is %d", ErrInvalidTokenResponse, expiresIn)
	}
	return now.Add(time.Duration(expiresIn) * time.Second).UTC(), nil
}

// earliestRefresh reads a number as Unix seconds and a string as RFC 3339,
// because OpenAI documents the field and not its format.
func earliestRefresh(value any, now time.Time, expiresAt time.Time) time.Time {
	var earliest time.Time
	switch v := value.(type) {
	case float64:
		if v > float64(now.Unix()) && v < float64(expiresAt.Unix()) {
			earliest = time.Unix(int64(v), 0)
		}
	case string:
		if parsed, err := time.Parse(time.RFC3339, v); err == nil {
			earliest = parsed
		}
	default:
		return time.Time{}
	}
	if !earliest.After(now) || !earliest.Before(expiresAt) {
		return time.Time{}
	}
	return earliest.UTC()
}
