package openai

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
)

const (
	visibilityListed = "list"
)

type (
	listedModel struct {
		Slug        string `json:"slug"`
		DisplayName string `json:"display_name"`
		Visibility  string `json:"visibility"`
	}

	modelCatalog struct {
		baseURL    string
		httpClient *http.Client
	}
)

func (c modelCatalog) defaultModel(ctx context.Context, token string) (listedModel, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/models", nil)
	if err != nil {
		return listedModel{}, fmt.Errorf("listing models: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return listedModel{}, fmt.Errorf("listing models: %w: %w", ErrUnavailable, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDocumentSize))
	if err != nil {
		return listedModel{}, fmt.Errorf("listing models: %w: %w", ErrUnavailable, err)
	}
	failure := newResponseError(resp)
	if resp.StatusCode != http.StatusOK {
		failure.Code = errorCode(body)
		return listedModel{}, fmt.Errorf("listing models: %w: %w", failure.class(), failure)
	}

	var catalog struct {
		Models []listedModel `json:"models"`
	}
	if json.Unmarshal(body, &catalog) != nil {
		return listedModel{}, fmt.Errorf("listing models: %w: %w", ErrUnreadableModels, failure)
	}
	listed := slices.DeleteFunc(catalog.Models, func(m listedModel) bool {
		return m.Visibility != visibilityListed
	})
	if len(listed) == 0 {
		return listedModel{}, fmt.Errorf("listing models: %w: %w", ErrNoModel, failure)
	}
	model := inexpensive(listed)
	model.DisplayName = cmp.Or(model.DisplayName, model.Slug)
	return model, nil
}

func inexpensive(listed []listedModel) listedModel {
	for _, family := range []string{"luna", "terra"} {
		i := slices.IndexFunc(listed, func(m listedModel) bool {
			return strings.HasSuffix(m.Slug, "-"+family)
		})
		if i >= 0 {
			return listed[i]
		}
	}
	return listed[0]
}
