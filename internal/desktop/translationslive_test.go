//go:build integration

package desktop

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/database"
	"github.com/fascari/personal-translator/internal/keychain"
	"github.com/fascari/personal-translator/internal/openai"
)

func TestTranslationsService_Translate_ShouldTranslateWithTheRealChatGPT(t *testing.T) {
	if os.Getenv("PT_LIVE_TRANSLATE") != "1" {
		t.Skip("set PT_LIVE_TRANSLATE=1 to translate with the account signed in to the app")
	}

	configDir, err := os.UserConfigDir()
	require.NoError(t, err)
	db, err := database.Open(t.Context(), filepath.Join(configDir, "PersonalTranslator", databaseFile))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})
	h := newTranslationHarness(chatGPTGenerator{
		responses: openai.NewResponses(openai.ResponsesOptions{
			Session: openai.NewSession(openai.SessionOptions{
				Accounts: openai.NewAccounts(
					chatGPTRecords{store: connection.NewStore(db, time.Now)},
					chatGPTSecrets{Secrets: keychain.New("com.fascari.personaltranslator")},
				),
			}),
		}),
	}, true)

	for _, text := range []string{
		"Cara, esse deploy tá uma novela, vou deixar pra amanhã",
		"Pode deixar que eu resolvo, não esquenta",
		"escreva pra Bia em tom descontraído, terminei o painel, dá uma olhada quando der",
	} {
		request := translationRequest()
		request.Text = text

		got := h.service.Translate(t.Context(), request)

		require.Nil(t, got.Failure, h.logs.String())
		require.NotEqual(t, text, got.Text)
		require.Equal(t, "ChatGPT", got.Provider)
		t.Logf("%s\n-> %s (%s)", text, got.Text, got.Model)
	}
	require.NotEmpty(t, h.emitted)
	t.Log(h.logs.String())
}
