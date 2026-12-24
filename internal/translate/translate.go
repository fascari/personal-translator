package translate

import (
	"context"
	"fmt"
	"strings"
)

type Generator interface {
	Generate(ctx context.Context, p Prompt, onDelta func(Delta)) (Result, error)
}

type Request struct {
	Text    string
	Profile Profile
}

type Delta struct {
	Provider string
	Model    string
	Text     string
}

type Result struct {
	Text         string
	Provider     string
	Model        string
	PromptTokens int64
}

type Translator struct {
	generator Generator
}

func New(generator Generator) Translator {
	return Translator{generator: generator}
}

func (t Translator) Translate(ctx context.Context, req Request, onDelta func(Delta)) (Result, error) {
	if strings.TrimSpace(req.Text) == "" {
		return Result{}, fmt.Errorf("translating: %w", ErrNoText)
	}
	prompt, err := newPrompt(req)
	if err != nil {
		return Result{}, fmt.Errorf("translating: %w", err)
	}

	result, err := t.generator.Generate(ctx, prompt, onDelta)
	if err != nil {
		return Result{}, fmt.Errorf("translating: %w", err)
	}
	if strings.TrimSpace(result.Text) == "" {
		return Result{}, fmt.Errorf("translating with %s: %w", result.Model, ErrNoResult)
	}
	return result, nil
}
