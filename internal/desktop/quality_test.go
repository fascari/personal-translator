//go:build quality

package desktop

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/database"
	"github.com/fascari/personal-translator/internal/keychain"
	"github.com/fascari/personal-translator/internal/openai"
	"github.com/fascari/personal-translator/internal/profile"
	"github.com/fascari/personal-translator/internal/translate"
)

const (
	refinedPair = "12"
)

type (
	chosenModelGenerator struct {
		translate.Generator
		model string
	}

	qualityPair struct {
		title    string
		source   string
		expected string
		notes    string
	}
)

func (g chosenModelGenerator) Generate(ctx context.Context, p translate.Prompt, onDelta func(translate.Delta)) (translate.Result, error) {
	p.Model = g.model
	return g.Generator.Generate(ctx, p, onDelta)
}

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

func qualityMemory(t *testing.T) string {
	t.Helper()

	home, err := os.UserHomeDir()
	require.NoError(t, err)
	return filepath.Join(home, ".ai-memory", "personal-translator")
}

func qualityPairs(t *testing.T) []qualityPair {
	t.Helper()

	pairs := readQualityPairs(t, filepath.Join(qualityMemory(t), "specs", "v1", "quality-pairs.md"))
	require.NotEmpty(t, pairs)
	return pairs
}

func signedInChatGPT(t *testing.T) translate.Generator {
	t.Helper()

	configDir, err := os.UserConfigDir()
	require.NoError(t, err)
	db, err := database.Open(t.Context(), filepath.Join(configDir, "PersonalTranslator", databaseFile))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})
	return chatGPTGenerator{
		responses: openai.NewResponses(openai.ResponsesOptions{
			Session: openai.NewSession(openai.SessionOptions{
				Accounts: openai.NewAccounts(
					chatGPTRecords{store: connection.NewStore(db, time.Now)},
					chatGPTSecrets{Secrets: keychain.New("com.fascari.personaltranslator")},
				),
			}),
		}),
	}
}

func installedOllama(t *testing.T, model string) translate.Generator {
	t.Helper()

	access := ollamaAt(t, os.Getenv("OLLAMA_HOST"))
	installed, err := access.Models(t.Context())
	require.NoError(t, err)
	require.Contains(t, installed.Models, ModelDTO{
		ID:   model,
		Name: model,
	})
	return chosenModelGenerator{
		Generator: ollamaGenerator{access: access},
		model:     model,
	}
}

func newQualityHarness(t *testing.T) (*translationHarness, TranslationRequestDTO) {
	t.Helper()

	document, err := os.ReadFile(filepath.Join(qualityMemory(t), "personal-profile.json"))
	require.NoError(t, err)
	voice, err := profile.Decode(document)
	require.NoError(t, err)

	var generator translate.Generator
	if model := os.Getenv("QUALITY_OLLAMA_MODEL"); model != "" {
		generator = installedOllama(t, model)
	} else {
		generator = signedInChatGPT(t)
	}
	h := newTranslationHarness(generator, false)
	h.service.profiles = profile.NewStore(openDatabase(t), time.Now)
	imported, err := h.service.profiles.Create(t.Context(), voice)
	require.NoError(t, err)
	request := translationRequest()
	request.ProfileID = imported.ID
	return h, request
}

func TestTranslationsService_Translate_ShouldPrintTheQualityPairs(t *testing.T) {
	pairs := qualityPairs(t)
	h, request := newQualityHarness(t)

	for _, pair := range pairs {
		require.NotEmpty(t, pair.source, pair.title)
		request.Text = pair.source
		start := time.Now()

		got := h.service.Translate(t.Context(), request)

		took := time.Since(start).Round(time.Millisecond)
		require.Nil(t, got.Failure, h.logs.String())
		t.Logf("%s (%s, %s)\n\nPT:\n%s\n\nEXPECTED:\n%s\n\nACTUAL:\n%s\n\nNOTES:\n%s\n", pair.title, got.Model, took, pair.source, pair.expected, got.Text, pair.notes)
	}
}

func TestTranslationsService_Translate_ShouldPrintARefinedPair(t *testing.T) {
	pairs := qualityPairs(t)
	chosen := slices.IndexFunc(pairs, func(p qualityPair) bool {
		return strings.HasPrefix(p.title, refinedPair)
	})
	require.GreaterOrEqual(t, chosen, 0)
	h, request := newQualityHarness(t)
	request.Text = pairs[chosen].source
	result := h.service.Translate(t.Context(), request)
	require.Nil(t, result.Failure, h.logs.String())
	t.Logf("%s (%s)\n\nTRANSLATED:\n%s\n", pairs[chosen].title, result.Model, result.Text)

	for _, instruction := range []string{
		"tira o hey",
		"link numa palavra",
	} {
		request.Refinement = &RefinementDTO{
			Previous:    result.Text,
			Instruction: instruction,
		}
		start := time.Now()

		result = h.service.Translate(t.Context(), request)

		took := time.Since(start).Round(time.Millisecond)
		require.Nil(t, result.Failure, h.logs.String())
		t.Logf("%s (%s)\n\nREFINED:\n%s\n", instruction, took, result.Text)
	}
}
