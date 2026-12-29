package translate

import (
	"context"
	"fmt"
	"strings"
)

type (
	Generator interface {
		Generate(ctx context.Context, p Prompt, onDelta func(Delta)) (Result, error)
	}

	Delta struct {
		Provider string
		Model    string
		Text     string
		Attempt  int
	}

	Attempt struct {
		Provider string
		Model    string
		Err      error
	}

	Result struct {
		Text         string
		Provider     string
		Model        string
		PromptTokens int64
		Failed       []Attempt
	}

	Translator struct {
		generator Generator
	}
)

func New(generator Generator) Translator {
	return Translator{generator: generator}
}

func (t Translator) Run(ctx context.Context, req Request, onDelta func(Delta)) (Result, error) {
	if err := req.validate(); err != nil {
		return Result{}, fmt.Errorf("checking the request: %w", err)
	}
	prompt, err := newPrompt(req)
	if err != nil {
		return Result{}, fmt.Errorf("running %s: %w", req.Operation, err)
	}

	result, err := t.generator.Generate(ctx, prompt, onDelta)
	if err != nil {
		return Result{}, fmt.Errorf("running %s: %w", req.Operation, err)
	}
	if strings.TrimSpace(result.Text) == "" {
		return Result{}, fmt.Errorf("running %s with %s: %w", req.Operation, result.Model, ErrNoResult)
	}
	return result, nil
}
