package openai

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"runtime/debug"
	"strconv"
	"sync/atomic"
	"time"
)

const (
	callbackPath    = "/auth/callback"
	entrancePath    = "/start/"
	callbackPage    = "<!doctype html><meta charset=utf-8><meta name=color-scheme content=\"light dark\"><title>Personal Translator</title><h1>Return to Personal Translator</h1><p>You can close this tab.</p>"
	shutdownTimeout = 2 * time.Second
	headerTimeout   = 5 * time.Second
)

type (
	loopback struct {
		redirectURI string
		addr        *net.TCPAddr
		state       string
		server      *http.Server
		mux         *http.ServeMux
		received    atomic.Bool
		results     chan url.Values
		served      chan struct{}
		err         error
	}
)

func listen(ctx context.Context, state string) (*loopback, error) {
	var config net.ListenConfig
	ln, err := config.Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listening on loopback: %w", err)
	}

	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return nil, errors.Join(fmt.Errorf("loopback address is %T, not TCP", ln.Addr()), ln.Close())
	}

	lb := &loopback{
		addr:    addr,
		state:   state,
		mux:     http.NewServeMux(),
		results: make(chan url.Values, 1),
		served:  make(chan struct{}),
	}
	lb.redirectURI = lb.address(callbackPath)
	lb.mux.HandleFunc("GET "+callbackPath, lb.handleCallback)
	lb.server = &http.Server{
		Handler:           onlyGet(lb.mux),
		ReadHeaderTimeout: headerTimeout,
	}

	go lb.serve(ln)
	return lb, nil
}

// serveEntrance hides target, which can hold an ID token, behind a one-use
// address, because every user of the Mac can read process arguments.
func (lb *loopback) serveEntrance(target string) string {
	var used atomic.Bool
	path := entrancePath + rand.Text()
	lb.mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		if !used.CompareAndSwap(false, true) {
			http.NotFound(w, r)
			return
		}
		keepPrivate(w.Header())
		http.Redirect(w, r, target, http.StatusFound)
	})
	return lb.address(path)
}

func (lb *loopback) address(path string) string {
	return "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(lb.addr.Port)) + path
}

func (lb *loopback) serve(ln net.Listener) {
	defer close(lb.served)
	defer func() {
		if r := recover(); r != nil {
			lb.err = fmt.Errorf("loopback server panic: %v\n%s", r, debug.Stack())
		}
	}()

	if err := lb.server.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		lb.err = err
	}
}

func (lb *loopback) handleCallback(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(lb.state)) != 1 {
		http.Error(w, "This page does not belong to the current sign-in.", http.StatusBadRequest)
		return
	}
	if !lb.received.CompareAndSwap(false, true) {
		http.NotFound(w, r)
		return
	}
	lb.results <- query

	header := w.Header()
	keepPrivate(header)
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Content-Security-Policy", "default-src 'none'")
	_, _ = w.Write([]byte(callbackPage))
}

// onlyGet exists because a "GET" pattern of http.ServeMux also matches HEAD.
func onlyGet(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func keepPrivate(header http.Header) {
	header.Set("Cache-Control", "no-store")
	header.Set("Referrer-Policy", "no-referrer")
}

func (lb *loopback) Wait(ctx context.Context) (url.Values, error) {
	select {
	case query := <-lb.results:
		return query, nil
	case <-lb.served:
		return nil, errors.Join(errLoopbackStopped, lb.err)
	case <-ctx.Done():
		return nil, fmt.Errorf("waiting for the browser: %w", context.Cause(ctx))
	}
}

func (lb *loopback) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := lb.server.Shutdown(ctx); err != nil {
		_ = lb.server.Close()
	}
	<-lb.served
}
