package translate

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTranslator_Run_ShouldRefuseAnInvalidRequestWithoutACall(t *testing.T) {
	tests := []struct {
		name   string
		change func(r *Request)
		want   error
	}{
		{
			name: "should refuse blank text",
			change: func(r *Request) {
				r.Text = " \n\t"
			},
			want: ErrNoText,
		},
		{
			name: "should refuse an unknown operation",
			change: func(r *Request) {
				r.Operation = "shared"
			},
			want: ErrInvalidRequest,
		},
		{
			name: "should refuse an unknown tone",
			change: func(r *Request) {
				r.Tone = "angry"
			},
			want: ErrInvalidRequest,
		},
		{
			name: "should refuse a language it does not know",
			change: func(r *Request) {
				r.Source = ""
			},
			want: ErrInvalidRequest,
		},
		{
			name: "should refuse to translate into the same language",
			change: func(r *Request) {
				r.Target = r.Source
			},
			want: ErrInvalidRequest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			generator := &fakeGenerator{result: Result{Text: "Hey"}}
			request := translateRequest("Oi")
			tt.change(&request)

			_, err := New(generator).Run(t.Context(), request, func(Delta) {})

			require.ErrorIs(t, err, tt.want)
			require.Empty(t, generator.prompts)
		})
	}
}
