package openai

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/go-jose/go-jose/v4"
)

const (
	maxDocumentSize = 1 << 20
)

type (
	// documentTransport replaces the body of a discovery or key document that
	// go-oidc could not use, because go-oidc quotes the whole body in its errors.
	documentTransport struct {
		next http.RoundTripper
	}
)

func (t documentTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(req)
	if err != nil || req.Method != http.MethodGet {
		return resp, err
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDocumentSize))
	if err := errors.Join(err, resp.Body.Close()); err != nil {
		return nil, err
	}
	var keys jose.JSONWebKeySet
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &keys) != nil {
		body = fmt.Appendf(nil, "request id %q", resp.Header.Get("x-request-id"))
		resp.ContentLength = int64(len(body))
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	return resp, nil
}
