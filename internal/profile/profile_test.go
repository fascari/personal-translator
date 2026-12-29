package profile

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func VoiceProfile() Profile {
	return Profile{
		Name:             "Ana",
		Description:      "Chat with the team",
		Instructions:     "Write <b>short</b> sentences & keep the jokes.",
		Audience:         "Engineers",
		Formality:        "Never stiff",
		DefaultTone:      Professional,
		DefaultOperation: Improve,
		Languages: Languages{
			Source: English,
			Target: Portuguese,
		},
		Terms: []Term{
			{
				Text: "deploy",
			},
			{
				Text:        "reunião",
				Translation: "sync",
			},
		},
		Examples: []Example{
			{
				Source: "Bora almoçar?",
				Result: "Lunch?",
			},
		},
		LocalOnly: true,
	}
}

func examples(count int) []Example {
	var list []Example
	for range count {
		list = append(list, Example{
			Source: "Oi",
			Result: "Hey",
		})
	}
	return list
}

func TestProfile_Validate_ShouldAcceptTheMostExamplesAllowed(t *testing.T) {
	p := VoiceProfile()
	p.Examples = examples(5)

	require.NoError(t, p.validate())
}

func TestProfile_Validate_ShouldSayWhatIsWrong(t *testing.T) {
	tests := []struct {
		name   string
		change func(p *Profile)
		want   string
	}{
		{
			name: "should ask for a name",
			change: func(p *Profile) {
				p.Name = ""
			},
			want: "it needs a name",
		},
		{
			name: "should limit the examples",
			change: func(p *Profile) {
				p.Examples = examples(6)
			},
			want: "it can have at most 5 examples",
		},
		{
			name: "should refuse an example without a result",
			change: func(p *Profile) {
				p.Examples[0].Result = " "
			},
			want: "each example needs both texts",
		},
		{
			name: "should refuse a term without a text",
			change: func(p *Profile) {
				p.Terms[1].Text = " "
			},
			want: "each term needs a text",
		},
		{
			name: "should refuse an unknown tone",
			change: func(p *Profile) {
				p.DefaultTone = "angry"
			},
			want: "its tone is not known",
		},
		{
			name: "should refuse an unknown operation",
			change: func(p *Profile) {
				p.DefaultOperation = "summarize"
			},
			want: "its operation is not known",
		},
		{
			name: "should refuse an unknown language",
			change: func(p *Profile) {
				p.Languages.Target = "xx"
			},
			want: "one of its languages is not known",
		},
		{
			name: "should refuse the same language twice",
			change: func(p *Profile) {
				p.Languages.Target = p.Languages.Source
			},
			want: "it needs two different languages",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := VoiceProfile()
			tt.change(&p)

			require.Equal(t, ErrInvalid{Reason: tt.want}, p.validate())
		})
	}
}
