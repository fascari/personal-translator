package openai

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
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

type HostIDs interface {
	EnsureHostID(ctx context.Context) (string, error)
}

type Options struct {
	Accounts    *Accounts
	HostIDs     HostIDs
	OpenBrowser func(url string) error
	AgentName   string

	Issuer        string
	HTTPClient    *http.Client
	SignInTimeout time.Duration
	Now           func() time.Time
}

type Auth struct {
	accounts    *Accounts
	hostIDs     HostIDs
	openBrowser func(url string) error
	agentName   string
	issuer      string
	httpClient  *http.Client
	timeout     time.Duration
	now         func() time.Time

	mu      sync.Mutex
	closed  bool
	running *attempt
}

type attempt struct {
	cancel context.CancelCauseFunc
	done   chan struct{}
}

func New(opts Options) *Auth {
	a := &Auth{
		accounts:    opts.Accounts,
		hostIDs:     opts.HostIDs,
		openBrowser: opts.OpenBrowser,
		agentName:   opts.AgentName,
		issuer:      cmp.Or(opts.Issuer, defaultIssuer),
		timeout:     cmp.Or(opts.SignInTimeout, defaultTimeout),
		now:         opts.Now,
	}
	if a.now == nil {
		a.now = time.Now
	}
	client := http.Client{
		Timeout: httpTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	if opts.HTTPClient != nil {
		client = *opts.HTTPClient
	}
	client.Transport = documentTransport{next: cmp.Or(client.Transport, http.DefaultTransport)}
	a.httpClient = &client
	return a
}

func (a *Auth) SignIn(ctx context.Context) (Account, error) {
	ctx, end, err := a.begin(ctx)
	if err != nil {
		return Account{}, fmt.Errorf("signing in to ChatGPT: %w", err)
	}
	defer end()

	saved, err := a.accounts.current(ctx)
	if err != nil && !errors.Is(err, errNoAccount) {
		return Account{}, fmt.Errorf("signing in to ChatGPT: %w", err)
	}

	granted, err := a.authorize(ctx, saved)
	if cause := context.Cause(ctx); cause != nil {
		return Account{}, fmt.Errorf("signing in to ChatGPT: %w", cause)
	}
	if err != nil {
		return Account{}, fmt.Errorf("signing in to ChatGPT: %w", err)
	}

	account, err := a.accounts.save(context.WithoutCancel(ctx), saved, granted)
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

	return oidc.ClientContext(ctx, a.httpClient), func() {
		stopTimer()
		cancel(nil)

		a.mu.Lock()
		defer a.mu.Unlock()
		a.running = nil
		close(running.done)
	}, nil
}

func (a *Auth) authorize(ctx context.Context, saved savedAccount) (session, error) {
	hint, err := a.accounts.idTokenHint(saved)
	if err != nil {
		return session{}, err
	}
	provider, err := oidc.NewProvider(ctx, a.issuer)
	if err != nil {
		return session{}, fmt.Errorf("discovering %s: %w", a.issuer, err)
	}
	hostID, err := a.hostIDs.EnsureHostID(ctx)
	if err != nil {
		return session{}, fmt.Errorf("reading the host id: %w", err)
	}

	lb, err := listen(ctx, rand.Text())
	if err != nil {
		return session{}, err
	}
	defer lb.Close()

	auth := authorization{
		provider:    provider,
		saved:       saved,
		now:         a.now,
		redirectURI: lb.redirectURI,
		state:       lb.state,
		nonce:       rand.Text(),
		verifier:    oauth2.GenerateVerifier(),
	}
	entrance := lb.serveEntrance(auth.url(authorizeHints{
		hostID:    hostID,
		agentName: a.agentName,
		idToken:   hint,
	}))
	if err := a.openBrowser(entrance); err != nil {
		return session{}, fmt.Errorf("opening the browser: %w", err)
	}

	callback, err := lb.Wait(ctx)
	if err != nil {
		return session{}, err
	}
	return auth.redeem(ctx, callback)
}
