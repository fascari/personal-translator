package desktop

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/profile"
	"github.com/fascari/personal-translator/internal/settings"
	"github.com/fascari/personal-translator/internal/translate"
)

var (
	//go:embed testdata/profile.json
	profileFile []byte
	//go:embed testdata/profile_dto.json
	profileForFrontend string
	//go:embed testdata/added_example_instructions.txt
	addedExampleInstructions string
)

type (
	fakeProfileFiles struct {
		path      string
		suggested string
	}

	profilesHarness struct {
		service *ProfilesService
		files   *fakeProfileFiles
		logs    *bytes.Buffer
		changes int
	}
)

func (f *fakeProfileFiles) ChooseImport() (string, error) {
	return f.path, nil
}

func (f *fakeProfileFiles) ChooseExport(filename string) (string, error) {
	f.suggested = filename
	return f.path, nil
}

func newProfilesHarness(t *testing.T) *profilesHarness {
	t.Helper()

	db := openDatabase(t)
	h := &profilesHarness{
		files: &fakeProfileFiles{},
		logs:  &bytes.Buffer{},
	}
	h.service = NewProfilesService(ProfilesOptions{
		Profiles:    profile.NewStore(db, time.Now),
		Preferences: settings.New(db),
		Files:       h.files,
		Logger:      slog.New(slog.NewTextHandler(h.logs, nil)),
		IsDevelopment: func() bool {
			return true
		},
		Changed: func() {
			h.changes++
		},
	})
	return h
}

func (h *profilesHarness) importFile(t *testing.T, content []byte) (*ProfileDTO, error) {
	t.Helper()

	h.files.path = filepath.Join(t.TempDir(), "import.json")
	require.NoError(t, os.WriteFile(h.files.path, content, 0o600))
	return h.service.Import(t.Context())
}

func TestProfilesService_List_ShouldStartWithTheNeutralProfile(t *testing.T) {
	h := newProfilesHarness(t)

	got, err := h.service.List(t.Context())

	require.NoError(t, err)
	require.Equal(t, "builtin:neutral", got.Selected)
	require.Equal(t, []ProfileDTO{
		{
			ID:               "builtin:neutral",
			IsBuiltIn:        true,
			Name:             "Neutral",
			Description:      "Natural, everyday language with no personal voice",
			Instructions:     "Write natural, everyday language with simple words, and with contractions where the language has them. Do not make the text more polished than the source.",
			DefaultTone:      "casual",
			DefaultOperation: "translate",
			SourceLanguage:   "pt-BR",
			TargetLanguage:   "en-US",
			Terms:            []TermDTO{},
			Examples:         []ExampleDTO{},
		},
	}, got.Profiles[:1])
}

func TestProfilesService_Import_ShouldGiveTheFrontendTheWholeProfile(t *testing.T) {
	h := newProfilesHarness(t)

	imported, err := h.importFile(t, profileFile)
	require.NoError(t, err)
	listed, err := h.service.List(t.Context())
	require.NoError(t, err)

	require.NotNil(t, imported)
	require.Equal(t, *imported, listed.Profiles[2])
	require.Equal(t, 1, h.changes)
	imported.ID = "PROFILE001"
	encoded, err := json.Marshal(imported)
	require.NoError(t, err)
	require.JSONEq(t, profileForFrontend, string(encoded))
}

func TestProfilesService_Import_ShouldSaveNothingWhenItCannot(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "should refuse another kind of file",
			content: `{"SECRET":1}`,
			want:    "This file is not a profile.",
		},
		{
			name:    "should refuse a profile of a newer app",
			content: `{"schemaVersion":99}`,
			want:    "This profile comes from a newer version of the app.",
		},
		{
			name:    "should say what is not valid",
			content: `{"schemaVersion":1,"name":""}`,
			want:    "This profile is not valid: it needs a name.",
		},
		{
			name:    "should refuse a file that is too large",
			content: string(bytes.Repeat([]byte("x"), maxProfileSize+1)),
			want:    "This file is too large for a profile.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newProfilesHarness(t)

			imported, err := h.importFile(t, []byte(tt.content))

			require.EqualError(t, err, tt.want)
			require.Nil(t, imported)
			require.Zero(t, h.changes)
			require.NotContains(t, h.logs.String(), "SECRET")
			listed, err := h.service.List(t.Context())
			require.NoError(t, err)
			require.Len(t, listed.Profiles, 2)
		})
	}
}

func TestProfilesService_ShouldDoNothingWhenAFileDialogIsClosed(t *testing.T) {
	h := newProfilesHarness(t)

	imported, importErr := h.service.Import(t.Context())
	exportErr := h.service.Export(t.Context(), profile.NeutralID)

	require.NoError(t, importErr)
	require.Nil(t, imported)
	require.NoError(t, exportErr)
	require.Zero(t, h.changes)
	require.Empty(t, h.logs.String())
}

func TestProfilesService_Export_ShouldWriteAFileThatImports(t *testing.T) {
	h := newProfilesHarness(t)
	imported, err := h.importFile(t, profileFile)
	require.NoError(t, err)
	h.files.path = filepath.Join(t.TempDir(), "export.json")
	require.NoError(t, os.WriteFile(h.files.path, []byte("old"), 0o644))

	require.NoError(t, h.service.Export(t.Context(), imported.ID))

	exported, err := os.ReadFile(h.files.path)
	require.NoError(t, err)
	require.Equal(t, string(profileFile), string(exported))
	require.Equal(t, "Chat - team.json", h.files.suggested)
	info, err := os.Stat(h.files.path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	left, err := os.ReadDir(filepath.Dir(h.files.path))
	require.NoError(t, err)
	require.Len(t, left, 1)
}

func TestProfilesService_Export_ShouldReportAFolderItCannotWriteTo(t *testing.T) {
	h := newProfilesHarness(t)
	h.files.path = filepath.Join(t.TempDir(), "missing", "export.json")

	err := h.service.Export(t.Context(), profile.NeutralID)

	require.EqualError(t, err, "The profile could not be exported. Try again.")
}

func TestProfilesService_ShouldManageAProfileAndTellTheWindows(t *testing.T) {
	h := newProfilesHarness(t)

	created, err := h.service.Create(t.Context())
	require.NoError(t, err)
	require.Equal(t, "New profile", created.Name)
	created.Name = "Ana"
	created.Terms = []TermDTO{
		{
			Text: "deploy",
		},
	}
	require.NoError(t, h.service.Save(t.Context(), created))
	copied, err := h.service.Duplicate(t.Context(), created.ID)
	require.NoError(t, err)
	require.NoError(t, h.service.Choose(t.Context(), copied.ID))
	listed, err := h.service.List(t.Context())
	require.NoError(t, err)

	want := created
	want.ID = copied.ID
	want.Name = "Ana 2"
	require.Equal(t, want, copied)
	require.Equal(t, []ProfileDTO{created, copied}, listed.Profiles[2:])
	require.Equal(t, copied.ID, listed.Selected)
	require.Equal(t, 4, h.changes)
}

func TestProfilesService_AddExample_ShouldReachTheNextTranslation(t *testing.T) {
	h := newProfilesHarness(t)
	created, err := h.service.Create(t.Context())
	require.NoError(t, err)
	want := created
	want.Examples = []ExampleDTO{
		{
			Source: "Tô atrasado",
			Result: "Running late",
		},
	}

	got, err := h.service.AddExample(t.Context(), created.ID, want.Examples[0], nil)
	require.NoError(t, err)
	listed, err := h.service.List(t.Context())
	require.NoError(t, err)

	require.Equal(t, want, got)
	require.Equal(t, want, listed.Profiles[2])
	require.Equal(t, 2, h.changes)

	var prompts []translate.Prompt
	translations := newTranslationHarness(fakeGenerator{
		pieces:  []string{resultText},
		prompts: &prompts,
	}, false)
	translations.service.profiles = h.service.profiles
	request := translationRequest()
	request.ProfileID = created.ID
	require.Nil(t, translations.service.Translate(t.Context(), request).Failure)
	require.Equal(t, []translate.Prompt{
		{
			Instructions: strings.TrimSuffix(addedExampleInstructions, "\n"),
			Input:        "<text_to_transform>\nSOURCE TEXT\n</text_to_transform>",
		},
	}, prompts)
}

func TestProfilesService_AddExample_ShouldReplaceTheChosenOneWhenFull(t *testing.T) {
	h := newProfilesHarness(t)
	want, err := h.service.Create(t.Context())
	require.NoError(t, err)
	added := ExampleDTO{
		Source: "Oi",
		Result: "Hey",
	}
	for range profile.MaxExamples {
		want, err = h.service.AddExample(t.Context(), want.ID, added, nil)
		require.NoError(t, err)
	}
	h.changes = 0
	added.Result = "Hi"

	_, err = h.service.AddExample(t.Context(), want.ID, added, nil)
	require.EqualError(t, err, "This profile is not valid: it can have at most 5 examples.")
	require.Zero(t, h.changes)

	got, err := h.service.AddExample(t.Context(), want.ID, added, new(4))
	require.NoError(t, err)
	want.Examples[4] = added
	require.Equal(t, want, got)
	require.Equal(t, 1, h.changes)
}

func TestProfilesService_Delete_ShouldReturnToNeutralWhenItWasActive(t *testing.T) {
	h := newProfilesHarness(t)
	created, err := h.service.Create(t.Context())
	require.NoError(t, err)
	require.NoError(t, h.service.Choose(t.Context(), created.ID))

	require.NoError(t, h.service.Delete(t.Context(), created.ID))

	listed, err := h.service.List(t.Context())
	require.NoError(t, err)
	require.Equal(t, profile.NeutralID, listed.Selected)
	require.EqualError(t, h.service.Choose(t.Context(), created.ID), "This profile no longer exists.")
}

func TestProfilesService_ShouldExplainThatBuiltInProfilesStay(t *testing.T) {
	h := newProfilesHarness(t)
	listed, err := h.service.List(t.Context())
	require.NoError(t, err)

	saveErr := h.service.Save(t.Context(), listed.Profiles[0])
	deleteErr := h.service.Delete(t.Context(), profile.NeutralID)

	require.EqualError(t, saveErr, "Built-in profiles can't be changed. Duplicate it first.")
	require.EqualError(t, deleteErr, "Built-in profiles can't be changed. Duplicate it first.")
	require.Zero(t, h.changes)
}

func TestProfilesService_Save_ShouldKeepEveryField(t *testing.T) {
	h := newProfilesHarness(t)
	created, err := h.service.Create(t.Context())
	require.NoError(t, err)
	var edited ProfileDTO
	require.NoError(t, json.Unmarshal([]byte(profileForFrontend), &edited))
	edited.ID = created.ID

	require.NoError(t, h.service.Save(t.Context(), edited))

	listed, err := h.service.List(t.Context())
	require.NoError(t, err)
	require.Equal(t, edited, listed.Profiles[2])
}

func TestProfilesService_Export_ShouldLeaveNothingBehindWhenItFails(t *testing.T) {
	h := newProfilesHarness(t)
	folder := t.TempDir()
	h.files.path = filepath.Join(folder, "taken.json")
	require.NoError(t, os.MkdirAll(filepath.Join(h.files.path, "inside"), 0o700))

	err := h.service.Export(t.Context(), profile.NeutralID)

	require.EqualError(t, err, "The profile could not be exported. Try again.")
	left, err := os.ReadDir(folder)
	require.NoError(t, err)
	require.Len(t, left, 1)
	require.Equal(t, "taken.json", left[0].Name())
}
