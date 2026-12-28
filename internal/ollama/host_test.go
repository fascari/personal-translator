package ollama

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseHost_ShouldAcceptWhatOllamaAccepts(t *testing.T) {
	tests := []struct {
		name      string
		address   string
		want      string
		wantLocal bool
	}{
		{
			name:      "should use the default address when there is none",
			address:   " ",
			want:      "http://127.0.0.1:11434",
			wantLocal: true,
		},
		{
			name:      "should add the default port to a bare name",
			address:   "localhost",
			want:      "http://localhost:11434",
			wantLocal: true,
		},
		{
			name:      "should keep another port",
			address:   "127.0.0.1:5000",
			want:      "http://127.0.0.1:5000",
			wantLocal: true,
		},
		{
			name:      "should add the loopback address to a bare port",
			address:   ":5000",
			want:      "http://127.0.0.1:5000",
			wantLocal: true,
		},
		{
			name:      "should reach a server that listens everywhere through the loopback address",
			address:   "0.0.0.0:11434",
			want:      "http://127.0.0.1:11434",
			wantLocal: true,
		},
		{
			name:      "should accept an IPv6 address",
			address:   "http://[::1]:11434/",
			want:      "http://[::1]:11434",
			wantLocal: true,
		},
		{
			name:    "should keep the zone of an IPv6 address usable",
			address: "http://[fe80::1%25en0]:11434",
			want:    "http://[fe80::1%25en0]:11434",
		},
		{
			name:    "should use the web port when the scheme is given",
			address: "https://models.example.com/ollama/",
			want:    "https://models.example.com:443/ollama",
		},
		{
			name:    "should say that another machine is not local",
			address: "192.168.1.5",
			want:    "http://192.168.1.5:11434",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseHost(tt.address)

			require.NoError(t, err)
			require.Equal(t, tt.want, got.String())
			require.Equal(t, tt.wantLocal, got.IsLocal())
		})
	}
}

func TestParseHost_ShouldRefuseAnAddressItCannotUse(t *testing.T) {
	tests := []struct {
		name    string
		address string
	}{
		{
			name:    "should refuse another scheme",
			address: "ftp://127.0.0.1",
		},
		{
			name:    "should refuse a password",
			address: "http://ana:SECRET-VALUE@127.0.0.1:11434",
		},
		{
			name:    "should refuse a query",
			address: "http://127.0.0.1:11434?key=SECRET-VALUE",
		},
		{
			name:    "should refuse a port that does not exist",
			address: "127.0.0.1:70000",
		},
		{
			name:    "should refuse spaces",
			address: "my mac SECRET-VALUE",
		},
		{
			name:    "should refuse the cloud of Ollama",
			address: "https://Ollama.com",
		},
		{
			name:    "should refuse a name under the cloud of Ollama",
			address: "https://api.ollama.com.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseHost(tt.address)

			require.ErrorIs(t, err, ErrInvalidHost)
			require.NotContains(t, err.Error(), "SECRET-VALUE")
		})
	}
}
