package translate

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTranslator_Run_ShouldRefuseAnInvalidRefinementWithoutACall(t *testing.T) {
	tests := []struct {
		name       string
		operation  Operation
		refinement Refinement
		want       error
	}{
		{
			name:      "should refuse a change to an explanation",
			operation: Explain,
			refinement: Refinement{
				Previous:    "Hey",
				Instruction: "shorter",
			},
			want: ErrInvalidRequest,
		},
		{
			name:      "should refuse a change to nothing",
			operation: Translate,
			refinement: Refinement{
				Previous:    " ",
				Instruction: "shorter",
			},
			want: ErrInvalidRequest,
		},
		{
			name:      "should refuse a blank change",
			operation: Translate,
			refinement: Refinement{
				Previous:    "Hey",
				Instruction: " \n",
			},
			want: ErrInvalidRequest,
		},
		{
			name:      "should refuse a change that is too long",
			operation: Improve,
			refinement: Refinement{
				Previous:    "Hey",
				Instruction: strings.Repeat("é", 301),
			},
			want: ErrLongInstruction,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			generator := &fakeGenerator{result: Result{Text: "Hey"}}
			request := translateRequest("Oi")
			request.Operation = tt.operation
			request.Refinement = &tt.refinement

			_, err := New(generator).Run(t.Context(), request, func(Delta) {})

			require.ErrorIs(t, err, tt.want)
			require.Empty(t, generator.prompts)
		})
	}
}

func TestTranslator_Run_ShouldAcceptTheLongestChange(t *testing.T) {
	generator := &fakeGenerator{result: Result{Text: "Hey"}}
	request := translateRequest("Oi")
	request.Refinement = &Refinement{
		Previous:    "Hey",
		Instruction: strings.Repeat("é", 300),
	}

	_, err := New(generator).Run(t.Context(), request, func(Delta) {})

	require.NoError(t, err)
	require.Len(t, generator.prompts, 1)
}
