package openai

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
)

const (
	refreshMargin = 5 * time.Minute
)

type (
	SessionOptions struct {
		Accounts *Accounts

		Issuer     string
		HTTPClient *http.Client
		Now        func() time.Time
	}

	Session struct {
		accounts *Accounts
		server   tokenServer
		now      func() time.Time
		turn     chan struct{}
		held     heldTokens

		closing      context.Context
		startClosing context.CancelFunc

		signedIn    context.Context
		endSignedIn context.CancelCauseFunc
	}

	heldTokens struct {
		accountID   string
		credentials credentials
		unsaved     bool
	}

	tokenAccess struct {
		token    string
		signedIn context.Context
	}
)

func NewSession(opts SessionOptions) *Session {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	s := &Session{
		accounts: opts.Accounts,
		server: tokenServer{
			issuer:     cmp.Or(opts.Issuer, defaultIssuer),
			httpClient: newAuthClient(opts.HTTPClient),
			now:        now,
			backoff:    revokeBackoff,
		},
		now:  now,
		turn: make(chan struct{}, 1),
	}
	s.closing, s.startClosing = context.WithCancel(context.Background())
	s.signedIn, s.endSignedIn = context.WithCancelCause(context.Background())
	return s
}

// SignOut returns ErrNotRevoked after the tokens left this Mac, so the user can
// still end the session in ChatGPT. After any other error, it can run again.
func (s *Session) SignOut(ctx context.Context, id string) error {
	leave, err := s.enter(ctx)
	if err != nil {
		return fmt.Errorf("signing out account %s: %w", id, err)
	}
	defer leave()

	saved, err := s.accounts.account(ctx, id)
	if err != nil {
		return fmt.Errorf("signing out account %s: %w", id, err)
	}
	creds, unread := s.credentialsToRevoke(id)
	if unread != nil && !needsSignIn(unread) {
		return fmt.Errorf("signing out account %s: %w", id, unread)
	}
	s.endSignedIn(errSignedOut)
	s.signedIn, s.endSignedIn = context.WithCancelCause(context.Background())

	notRevoked := unread
	if creds.Refresh != "" {
		notRevoked = s.revoke(ctx, creds)
	}

	s.held = heldTokens{}
	if err := s.accounts.signOut(context.WithoutCancel(ctx), saved); err != nil {
		return fmt.Errorf("signing out account %s: %w", id, err)
	}
	if notRevoked != nil {
		return fmt.Errorf("signing out account %s: %w: %w", id, ErrNotRevoked, notRevoked)
	}
	return nil
}

func (s *Session) AcknowledgeWelcome(ctx context.Context, id string) error {
	leave, err := s.enter(ctx)
	if err != nil {
		return fmt.Errorf("acknowledging the welcome of account %s: %w", id, err)
	}
	defer leave()

	saved, err := s.accounts.account(ctx, id)
	if err != nil {
		return fmt.Errorf("acknowledging the welcome of account %s: %w", id, err)
	}
	saved.metadata.WelcomeAcknowledged = true
	if err := s.accounts.saveRecord(ctx, saved); err != nil {
		return fmt.Errorf("acknowledging the welcome of account %s: %w", id, err)
	}
	return nil
}

// Close waits for a running refresh and saves its tokens, because the refresh
// token still in the Keychain no longer works.
func (s *Session) Close() {
	s.startClosing()
	s.turn <- struct{}{}
	if s.held.unsaved {
		s.saveHeld()
	}
	<-s.turn
}

func (s *Session) enter(ctx context.Context) (leave func(), err error) {
	select {
	case s.turn <- struct{}{}:
	case <-s.closing.Done():
		return nil, ErrClosed
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
	leave = func() {
		<-s.turn
	}
	if s.closing.Err() != nil {
		leave()
		return nil, ErrClosed
	}
	return leave, nil
}

func (s *Session) adopt(ctx context.Context, previous savedAccount, g grant) (Account, error) {
	leave, err := s.enter(ctx)
	if err != nil {
		return Account{}, err
	}
	defer leave()

	account, err := s.accounts.save(ctx, previous, g)
	if err != nil {
		return Account{}, err
	}
	s.held = heldTokens{
		accountID:   account.ConnectionID,
		credentials: g.credentials,
	}
	return account, nil
}

func (s *Session) ensureAccess(ctx context.Context) (tokenAccess, error) {
	leave, err := s.enter(ctx)
	if err != nil {
		return tokenAccess{}, fmt.Errorf("getting an access token: %w", err)
	}
	defer leave()
	return s.ensureAccessInTurn(ctx)
}

// renewAccess refreshes only while the rejected token is the one in use,
// because another request may have replaced it already.
func (s *Session) renewAccess(ctx context.Context, rejected tokenAccess) (tokenAccess, error) {
	leave, err := s.enter(ctx)
	if err != nil {
		return tokenAccess{}, fmt.Errorf("renewing an access token: %w", err)
	}
	defer leave()

	if s.held.credentials.Access == rejected.token {
		s.held.credentials.ExpiresAt = time.Time{}
	}
	return s.ensureAccessInTurn(ctx)
}

// rejectAccess keeps the credentials, because no refresh said they are spent.
func (s *Session) rejectAccess(ctx context.Context, rejected tokenAccess) error {
	leave, err := s.enter(ctx)
	if err != nil {
		return fmt.Errorf("rejecting an access token: %w", err)
	}
	defer leave()

	if s.held.credentials.Access != rejected.token {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	saved, err := s.accounts.account(ctx, s.held.accountID)
	if err != nil {
		return fmt.Errorf("rejecting an access token of account %s: %w", s.held.accountID, err)
	}
	return s.accounts.requireSignIn(ctx, saved)
}

func (s *Session) ensureAccessInTurn(ctx context.Context) (tokenAccess, error) {
	saved, err := s.accounts.current(ctx)
	if errors.Is(err, errNoAccount) {
		return tokenAccess{}, fmt.Errorf("getting an access token: %w: %w", ErrSignInRequired, err)
	}
	if err != nil {
		return tokenAccess{}, fmt.Errorf("getting an access token: %w", err)
	}
	id := saved.record.ID
	if saved.record.NeedsSignIn {
		return tokenAccess{}, fmt.Errorf("getting an access token of account %s: %w", id, ErrSignInRequired)
	}
	if !saved.metadata.PlanUsageEnabled {
		return tokenAccess{}, fmt.Errorf("getting an access token of account %s: %w", id, ErrPlanUsageOff)
	}

	creds, err := s.ensureCredentials(context.WithoutCancel(ctx), saved)
	if err != nil {
		return tokenAccess{}, fmt.Errorf("getting an access token of account %s: %w", id, err)
	}
	if !creds.allowPlanUsage() {
		saved.metadata.PlanUsageEnabled = false
		return tokenAccess{}, errors.Join(
			fmt.Errorf("getting an access token of account %s: %w", id, ErrPlanUsageOff),
			s.accounts.saveRecord(context.WithoutCancel(ctx), saved),
		)
	}
	return tokenAccess{
		token:    creds.Access,
		signedIn: s.signedIn,
	}, nil
}

func (s *Session) ensureCredentials(ctx context.Context, saved savedAccount) (credentials, error) {
	if err := s.hold(ctx, saved); err != nil {
		return credentials{}, err
	}
	creds := s.held.credentials
	if !creds.refreshDue(s.now()) {
		return creds, nil
	}

	next, err := s.server.refresh(ctx, creds)
	if errors.Is(err, ErrSignInRequired) {
		return credentials{}, errors.Join(err, s.expire(ctx, saved))
	}
	if err != nil && !creds.expired(s.now()) {
		return creds, nil
	}
	if err != nil {
		return credentials{}, err
	}
	s.held.credentials = next
	s.saveHeld()
	return next, nil
}

// hold avoids the Keychain, because a read can prompt. It reads again before a
// refresh, because another copy of the app may have replaced the refresh token.
func (s *Session) hold(ctx context.Context, saved savedAccount) error {
	id := saved.record.ID
	isHeld := s.held.accountID == id
	if isHeld && s.held.unsaved {
		s.saveHeld()
	}
	if isHeld && !s.held.credentials.refreshDue(s.now()) {
		return nil
	}

	stored, err := s.accounts.credentials(id)
	if needsSignIn(err) {
		s.held = heldTokens{}
		return errors.Join(
			fmt.Errorf("%w: %w", ErrSignInRequired, err),
			s.accounts.requireSignIn(ctx, saved),
		)
	}
	if err != nil && !isHeld {
		return err
	}
	if err == nil && (!isHeld || stored.SavedAt.After(s.held.credentials.SavedAt)) {
		s.held = heldTokens{
			accountID:   id,
			credentials: stored,
		}
	}
	return nil
}

// saveHeld leaves a failed save to the next request, because the tokens in memory still work.
func (s *Session) saveHeld() {
	err := s.accounts.saveCredentials(s.held.accountID, s.held.credentials)
	s.held.unsaved = err != nil
}

func (s *Session) expire(ctx context.Context, saved savedAccount) error {
	spent := s.held.credentials.withoutTokens()
	s.held = heldTokens{}
	return errors.Join(
		s.accounts.saveCredentials(saved.record.ID, spent),
		s.accounts.requireSignIn(ctx, saved),
	)
}

func (s *Session) credentialsToRevoke(id string) (credentials, error) {
	stored, err := s.accounts.storedCredentials(id)
	held := s.held.credentials
	if s.held.accountID == id && (err != nil || !stored.SavedAt.After(held.SavedAt)) {
		return held, nil
	}
	return stored, err
}

func (s *Session) revoke(ctx context.Context, creds credentials) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stop := context.AfterFunc(s.closing, func() {
		cancel(ErrClosed)
	})
	defer stop()
	return s.server.revoke(ctx, creds.ClientID, creds.Refresh)
}

func (t tokenAccess) bind(ctx context.Context) (bound context.Context, release func()) {
	bound, cancel := context.WithCancelCause(ctx)
	stop := context.AfterFunc(t.signedIn, func() {
		cancel(context.Cause(t.signedIn))
	})
	return bound, func() {
		stop()
		cancel(nil)
	}
}
