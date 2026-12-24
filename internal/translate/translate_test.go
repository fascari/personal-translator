package translate

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type (
	fakeGenerator struct {
		prompts []Prompt
		deltas  []Delta
		result  Result
		err     error
	}
)

func (f *fakeGenerator) Generate(_ context.Context, p Prompt, onDelta func(Delta)) (Result, error) {
	f.prompts = append(f.prompts, p)
	for _, delta := range f.deltas {
		onDelta(delta)
	}
	return f.result, f.err
}

func TestTranslator_Translate_ShouldStreamAndReturnTheResult(t *testing.T) {
	generator := &fakeGenerator{
		deltas: []Delta{
			{
				Provider: "Provider A",
				Model:    "Model A",
				Text:     "Hey",
			},
			{
				Provider: "Provider A",
				Model:    "Model A",
				Text:     " there",
			},
		},
		result: Result{
			Text:         "Hey there",
			Provider:     "Provider A",
			Model:        "Model A",
			PromptTokens: 42,
		},
	}
	request := Request{
		Text:    "Oi",
		Profile: Neutral(),
	}
	wantPrompt, err := newPrompt(request)
	require.NoError(t, err)
	var streamed []Delta

	got, err := New(generator).Translate(t.Context(), request, func(d Delta) {
		streamed = append(streamed, d)
	})

	require.NoError(t, err)
	require.Equal(t, generator.result, got)
	require.Equal(t, generator.deltas, streamed)
	require.Equal(t, []Prompt{wantPrompt}, generator.prompts)
}

func TestTranslator_Translate_ShouldRefuseBlankTextWithoutACall(t *testing.T) {
	generator := &fakeGenerator{}

	_, err := New(generator).Translate(t.Context(), Request{Text: " \n\t"}, func(Delta) {})

	require.ErrorIs(t, err, ErrNoText)
	require.Empty(t, generator.prompts)
}

func TestTranslator_Translate_ShouldFail(t *testing.T) {
	cause := errors.New("cable cut")
	tests := []struct {
		name      string
		generator *fakeGenerator
		wantErr   error
	}{
		{
			name: "should discard partial text when the provider fails",
			generator: &fakeGenerator{
				result: Result{Text: "Hey"},
				err:    cause,
			},
			wantErr: cause,
		},
		{
			name:      "should not present a blank result as a success",
			generator: &fakeGenerator{result: Result{Text: " \n"}},
			wantErr:   ErrNoResult,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := New(tt.generator).Translate(t.Context(), Request{Text: "Oi"}, func(Delta) {})

			require.ErrorIs(t, err, tt.wantErr)
			require.Empty(t, got)
			require.Len(t, tt.generator.prompts, 1)
		})
	}
}
