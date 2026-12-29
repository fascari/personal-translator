package profile

import (
	_ "embed"
	"testing"

	"github.com/stretchr/testify/require"
)

var (
	//go:embed testdata/voice.json
	voiceDocument string
)

func TestEncode_ShouldWriteTheVersionedDocument(t *testing.T) {
	encoded, err := Encode(VoiceProfile())

	require.NoError(t, err)
	require.Equal(t, voiceDocument, string(encoded))
}

func TestDecode_ShouldReadWhatEncodeWrote(t *testing.T) {
	p, err := Decode([]byte(voiceDocument))

	require.NoError(t, err)
	require.Equal(t, VoiceProfile(), p)
}

func TestDecode_ShouldFillWhatAFileLeavesOut(t *testing.T) {
	p, err := Decode([]byte(`{"schemaVersion":1,"name":" Ana "}`))

	require.NoError(t, err)
	require.Equal(t, Profile{
		Name:             "Ana",
		DefaultTone:      Casual,
		DefaultOperation: Translate,
		Languages: Languages{
			Source: Portuguese,
			Target: English,
		},
	}, p)
}

func TestDecode_ShouldRefuse(t *testing.T) {
	tests := []struct {
		name    string
		encoded string
		want    error
	}{
		{
			name:    "should refuse text that is not JSON",
			encoded: "SECRET",
			want:    ErrUnreadable,
		},
		{
			name:    "should refuse JSON without a version",
			encoded: `{"name":"SECRET"}`,
			want:    ErrUnreadable,
		},
		{
			name:    "should refuse a field it does not know",
			encoded: `{"schemaVersion":1,"name":"Ana","SECRET":true}`,
			want:    ErrUnreadable,
		},
		{
			name:    "should refuse a second document",
			encoded: `{"schemaVersion":1,"name":"Ana"}{"SECRET":1}`,
			want:    ErrUnreadable,
		},
		{
			name:    "should refuse a newer version even with new fields",
			encoded: `{"schemaVersion":2,"name":"Ana","SECRET":true}`,
			want: ErrNewerSchema{
				Found: 2,
				Known: 1,
			},
		},
		{
			name:    "should refuse a profile that breaks a rule",
			encoded: `{"schemaVersion":1}`,
			want:    ErrInvalid{Reason: "it needs a name"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Decode([]byte(tt.encoded))

			require.ErrorIs(t, err, tt.want)
			require.NotContains(t, err.Error(), "SECRET")
		})
	}
}
