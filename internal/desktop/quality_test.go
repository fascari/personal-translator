//go:build quality

package desktop

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/database"
	"github.com/fascari/personal-translator/internal/keychain"
	"github.com/fascari/personal-translator/internal/openai"
	"github.com/fascari/personal-translator/internal/profile"
)

type (
	qualityPair struct {
		title    string
		source   string
		expected string
		notes    string
	}
)

func readQualityPairs(t *testing.T, path string) []qualityPair {
	t.Helper()

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	heading := regexp.MustCompile(`(?m)^## (\d{2}\b.*)$`)
	field := regexp.MustCompile(`(?m)^(PT|Expected|Notes|Context|Rejected output|Accepted-version notes)\b[^:\n]*:`)

	document := string(content)
	headings := heading.FindAllStringSubmatchIndex(document, -1)
	var pairs []qualityPair
	for i, h := range headings {
		end := len(document)
		if i+1 < len(headings) {
			end = headings[i+1][0]
		}
		block, _, _ := strings.Cut(document[h[1]:end], "\n## ")
		values := map[string]string{}
		fields := field.FindAllStringSubmatchIndex(block, -1)
		for j, f := range fields {
			fieldEnd := len(block)
			if j+1 < len(fields) {
				fieldEnd = fields[j+1][0]
			}
			values[block[f[2]:f[3]]] = strings.TrimSpace(block[f[1]:fieldEnd])
		}
		pairs = append(pairs, qualityPair{
			title:    document[h[2]:h[3]],
			source:   values["PT"],
			expected: values["Expected"],
			notes:    values["Notes"],
		})
	}
	return pairs
}

func TestTranslationsService_Translate_ShouldPrintTheQualityPairs(t *testing.T) {
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	memory := filepath.Join(home, ".ai-memory", "personal-translator")
	pairs := readQualityPairs(t, filepath.Join(memory, "specs", "v1", "quality-pairs.md"))
	require.NotEmpty(t, pairs)
	document, err := os.ReadFile(filepath.Join(memory, "personal-profile.json"))
	require.NoError(t, err)
	voice, err := profile.Decode(document)
	require.NoError(t, err)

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
	}, false)
	h.service.profiles = profile.NewStore(openDatabase(t), time.Now)
	imported, err := h.service.profiles.Create(t.Context(), voice)
	require.NoError(t, err)

	for _, pair := range pairs {
		require.NotEmpty(t, pair.source, pair.title)
		request := translationRequest()
		request.ProfileID = imported.ID
		request.Text = pair.source

		got := h.service.Translate(t.Context(), request)

		require.Nil(t, got.Failure, h.logs.String())
		t.Logf("%s (%s)\n\nPT:\n%s\n\nEXPECTED:\n%s\n\nACTUAL:\n%s\n\nNOTES:\n%s\n", pair.title, got.Model, pair.source, pair.expected, got.Text, pair.notes)
	}
}
