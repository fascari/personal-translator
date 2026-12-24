package openai

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const (
	defaultIssuer  = "https://auth.openai.com"
	defaultTimeout = 10 * time.Minute
	httpTimeout    = 15 * time.Second
)

type (
	HostIDs interface {
		EnsureHostID(ctx context.Context) (string, error)
	}

	Options struct {
		Session     *Session
		HostIDs     HostIDs
		OpenBrowser func(url string) error
		AgentName   string

		SignInTimeout time.Duration
	}

	Auth struct {
		session     *Session
		accounts    *Accounts
		hostIDs     HostIDs
		openBrowser func(url string) error
		agentName   string
		server      tokenServer
		timeout     time.Duration

		mu      sync.Mutex
		closed  bool
		running *attempt
	}

	attempt struct {
		cancel context.CancelCauseFunc
		done   chan struct{}
	}
)

func New(opts Options) *Auth {
	return &Auth{
		session:     opts.Session,
		accounts:    opts.Session.accounts,
		hostIDs:     opts.HostIDs,
		openBrowser: opts.OpenBrowser,
		agentName:   opts.AgentName,
		server:      opts.Session.server,
		timeout:     cmp.Or(opts.SignInTimeout, defaultTimeout),
	}
}

func (a *Auth) SignIn(ctx context.Context) (Account, error) {
	return a.connect(ctx, false)
}

// EnablePlanUsage signs in again with the consent screen, because a returning
// sign-in skips it and keeps the answer the user gave before.
func (a *Auth) EnablePlanUsage(ctx context.Context) (Account, error) {
	return a.connect(ctx, true)
}

func (a *Auth) connect(ctx context.Context, askConsent bool) (Account, error) {
	ctx, end, err := a.begin(ctx)
	if err != nil {
		return Account{}, fmt.Errorf("signing in to ChatGPT: %w", err)
	}
	defer end()

	saved, err := a.accounts.current(ctx)
	if err != nil && !errors.Is(err, errNoAccount) {
		return Account{}, fmt.Errorf("signing in to ChatGPT: %w", err)
	}

	granted, err := a.authorize(ctx, saved, askConsent)
	if cause := context.Cause(ctx); cause != nil {
		return Account{}, fmt.Errorf("signing in to ChatGPT: %w", cause)
	}
	if err != nil {
		return Account{}, fmt.Errorf("signing in to ChatGPT: %w", err)
	}

	account, err := a.session.adopt(context.WithoutCancel(ctx), saved, granted)
	if err != nil {
		return Account{}, fmt.Errorf("signing in to ChatGPT: %w", err)
	}
	return account, nil
}

func (a *Auth) CancelSignIn() {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.running != nil {
		a.running.cancel(ErrSignInCancelled)
	}
}

func (a *Auth) Close() {
	a.mu.Lock()
	a.closed = true
	running := a.running
	a.mu.Unlock()

	if running != nil {
		running.cancel(ErrClosed)
		<-running.done
	}
}

func (a *Auth) begin(ctx context.Context) (signInCtx context.Context, end func(), err error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.closed {
		return nil, nil, ErrClosed
	}
	if a.running != nil {
		return nil, nil, ErrSignInInProgress
	}

	ctx, cancel := context.WithCancelCause(ctx)
	ctx, stopTimer := context.WithTimeoutCause(ctx, a.timeout, ErrSignInTimedOut)
	running := &attempt{
		cancel: cancel,
		done:   make(chan struct{}),
	}
	a.running = running

	return oidc.ClientContext(ctx, a.server.httpClient), func() {
		stopTimer()
		cancel(nil)

		a.mu.Lock()
		defer a.mu.Unlock()
		a.running = nil
		close(running.done)
	}, nil
}

func (a *Auth) authorize(ctx context.Context, saved savedAccount, askConsent bool) (grant, error) {
	idToken, err := a.accounts.idTokenHint(saved)
	if err != nil {
		return grant{}, err
	}
	provider, err := oidc.NewProvider(ctx, a.server.issuer)
	if err != nil {
		return grant{}, fmt.Errorf("discovering %s: %w", a.server.issuer, err)
	}
	hostID, err := a.hostIDs.EnsureHostID(ctx)
	if err != nil {
		return grant{}, fmt.Errorf("reading the host id: %w", err)
	}

	lb, err := listen(ctx, rand.Text())
	if err != nil {
		return grant{}, err
	}
	defer lb.Close()

	auth := authorization{
		provider:    provider,
		server:      a.server,
		saved:       saved,
		redirectURI: lb.redirectURI,
		state:       lb.state,
		nonce:       rand.Text(),
		verifier:    oauth2.GenerateVerifier(),
	}
	entrance := lb.serveEntrance(auth.url(authorizeHints{
		hostID:     hostID,
		agentName:  a.agentName,
		idToken:    idToken,
		askConsent: askConsent,
	}))
	if err := a.openBrowser(entrance); err != nil {
		return grant{}, fmt.Errorf("opening the browser: %w", err)
	}

	callback, err := lb.Wait(ctx)
	if err != nil {
		return grant{}, err
	}
	return auth.redeem(ctx, callback)
}
