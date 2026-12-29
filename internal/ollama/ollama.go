package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"
)

const (
	lookupTimeout   = 3 * time.Second
	chatTimeout     = 5 * time.Minute
	maxDocumentSize = 4 << 20
)

type (
	Options struct {
		Host Host
	}

	Client struct {
		host          Host
		httpClient    *http.Client
		lookupTimeout time.Duration
		chatTimeout   time.Duration
	}
)

func New(opts Options) *Client {
	return &Client{
		host: opts.Host,
		httpClient: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		lookupTimeout: lookupTimeout,
		chatTimeout:   chatTimeout,
	}
}

func (c *Client) Version(ctx context.Context) (string, error) {
	var document struct {
		Version string `json:"version"`
	}
	err := c.fetch(ctx, "/api/version", &document)
	if err == nil && document.Version == "" {
		return "", fmt.Errorf("detecting Ollama at %s: %w", c.host, ErrUnreadable)
	}
	if err != nil {
		return "", fmt.Errorf("detecting Ollama at %s: %w", c.host, err)
	}
	return document.Version, nil
}

func (c *Client) Models(ctx context.Context) ([]Model, error) {
	var document struct {
		Models []listedModel `json:"models"`
	}
	if err := c.fetch(ctx, "/api/tags", &document); err != nil {
		return nil, fmt.Errorf("listing the models of %s: %w", c.host, err)
	}

	var models []Model
	for _, m := range document.Models {
		if !m.isRemote() && m.canWrite() {
			models = append(models, Model{
				Name:      m.Name,
				IsDefault: len(models) == 0,
			})
		}
	}
	return models, nil
}

func (c *Client) Stream(ctx context.Context, req ChatRequest, onDelta func(ChatDelta)) (ChatResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.chatTimeout)
	defer cancel()

	models, err := c.Models(ctx)
	if err != nil {
		return ChatResponse{}, fmt.Errorf("asking Ollama: %w", err)
	}
	if len(models) == 0 {
		return ChatResponse{}, fmt.Errorf("asking Ollama at %s: %w", c.host, ErrNoModel)
	}
	model := models[0]
	requested := slices.IndexFunc(models, func(m Model) bool {
		return m.Name == req.Model
	})
	if requested < 0 && req.ExactModel {
		return ChatResponse{}, fmt.Errorf("asking for model %q: %w", req.Model, ErrModelGone)
	}
	if requested >= 0 {
		model = models[requested]
	}

	response, err := c.ask(ctx, model, req, onDelta)
	if err != nil {
		return ChatResponse{}, AskError{
			Model: model.Name,
			Err:   err,
		}
	}
	return response, nil
}

func (c *Client) ask(ctx context.Context, model Model, req ChatRequest, onDelta func(ChatDelta)) (ChatResponse, error) {
	body, err := c.openChat(ctx, model, req)
	if err != nil {
		return ChatResponse{}, err
	}
	defer func() {
		_ = body.Close()
	}()
	response, err := readChat(body, model, onDelta)
	if ctx.Err() != nil {
		return ChatResponse{}, ctx.Err()
	}
	return response, err
}

func (c *Client) openChat(ctx context.Context, model Model, req ChatRequest) (io.ReadCloser, error) {
	payload, err := json.Marshal(newChatBody(model, req))
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.host.String()+"/api/chat", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, connectionError(ctx, err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, statusError(resp.StatusCode)
	}
	return resp.Body, nil
}

func (c *Client) fetch(ctx context.Context, path string, document any) error {
	lookup, cancel := context.WithTimeout(ctx, c.lookupTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(lookup, http.MethodGet, c.host.String()+path, nil)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return connectionError(ctx, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDocumentSize))
	if err != nil {
		return connectionError(ctx, err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return ErrUnreadable
	}
	if resp.StatusCode != http.StatusOK {
		return statusError(resp.StatusCode)
	}
	if json.Unmarshal(body, document) != nil {
		return ErrUnreadable
	}
	return nil
}

func connectionError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fmt.Errorf("%w: %w", ErrNotRunning, err)
}
