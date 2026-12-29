package desktop

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/fascari/personal-translator/internal/profile"
	"github.com/fascari/personal-translator/internal/settings"
	"github.com/fascari/personal-translator/internal/translate"
)

const (
	newProfileName = "New profile"
)

type (
	TermDTO struct {
		Text        string `json:"text"`
		Translation string `json:"translation"`
	}

	ExampleDTO struct {
		Source string `json:"source"`
		Result string `json:"result"`
	}

	ProfileDTO struct {
		ID               string       `json:"id"`
		IsBuiltIn        bool         `json:"isBuiltIn"`
		Name             string       `json:"name"`
		Description      string       `json:"description"`
		Instructions     string       `json:"instructions"`
		Audience         string       `json:"audience"`
		Formality        string       `json:"formality"`
		DefaultTone      string       `json:"defaultTone"`
		DefaultOperation string       `json:"defaultOperation"`
		SourceLanguage   string       `json:"sourceLanguage"`
		TargetLanguage   string       `json:"targetLanguage"`
		Terms            []TermDTO    `json:"terms"`
		Examples         []ExampleDTO `json:"examples"`
		LocalOnly        bool         `json:"localOnly"`
	}

	ProfilesDTO struct {
		Profiles []ProfileDTO `json:"profiles"`
		Selected string       `json:"selected"`
	}

	ProfilesOptions struct {
		Profiles      profile.Store
		Preferences   settings.Store
		Files         profileFiles
		Logger        *slog.Logger
		IsDevelopment func() bool
		Changed       func()
	}

	ProfilesService struct {
		profiles      profile.Store
		preferences   settings.Store
		files         profileFiles
		logger        *slog.Logger
		isDevelopment func() bool
		changed       func()
	}
)

func NewProfilesService(opts ProfilesOptions) *ProfilesService {
	return &ProfilesService{
		profiles:      opts.Profiles,
		preferences:   opts.Preferences,
		files:         opts.Files,
		logger:        opts.Logger,
		isDevelopment: opts.IsDevelopment,
		changed:       opts.Changed,
	}
}

func (s *ProfilesService) List(ctx context.Context) (ProfilesDTO, error) {
	profiles, err := s.profiles.List(ctx)
	if err != nil {
		return ProfilesDTO{}, s.fail("list the profiles", "The profiles could not be read.", err)
	}
	preferences, err := s.preferences.Preferences(ctx)
	if err != nil {
		return ProfilesDTO{}, s.fail("read the active profile", "The profiles could not be read.", err)
	}

	listed := ProfilesDTO{
		Profiles: make([]ProfileDTO, 0, len(profiles)),
		Selected: profile.NeutralID,
	}
	for _, p := range profiles {
		listed.Profiles = append(listed.Profiles, newProfileDTO(p))
		if p.ID == preferences.ActiveProfile {
			listed.Selected = p.ID
		}
	}
	return listed, nil
}

func (s *ProfilesService) Choose(ctx context.Context, id string) error {
	if _, err := s.profiles.Fetch(ctx, id); err != nil {
		return s.fail("choose a profile", "The profile could not be changed. Try again.", err)
	}
	if err := s.preferences.SaveActiveProfile(ctx, id); err != nil {
		return s.fail("choose a profile", "The profile could not be changed. Try again.", err)
	}
	s.changed()
	return nil
}

func (s *ProfilesService) Create(ctx context.Context) (ProfileDTO, error) {
	return s.add(ctx, profile.Profile{Name: newProfileName})
}

func (s *ProfilesService) Duplicate(ctx context.Context, id string) (ProfileDTO, error) {
	p, err := s.profiles.Fetch(ctx, id)
	if err != nil {
		return ProfileDTO{}, s.fail("duplicate a profile", "The profile could not be duplicated. Try again.", err)
	}
	return s.add(ctx, p)
}

func (s *ProfilesService) add(ctx context.Context, p profile.Profile) (ProfileDTO, error) {
	created, err := s.profiles.Create(ctx, p)
	if err != nil {
		return ProfileDTO{}, s.fail("create a profile", "The profile could not be created. Try again.", err)
	}
	s.changed()
	return newProfileDTO(created), nil
}

func (s *ProfilesService) Save(ctx context.Context, p ProfileDTO) error {
	if err := s.profiles.Save(ctx, p.toProfile()); err != nil {
		return s.fail("save a profile", "The profile could not be saved. Try again.", err)
	}
	s.changed()
	return nil
}

func (s *ProfilesService) AddExample(ctx context.Context, id string, e ExampleDTO, replace *int) (ProfileDTO, error) {
	changed, err := s.profiles.AddExample(ctx, id, profile.Example(e), replace)
	if err != nil {
		return ProfileDTO{}, s.fail("add an example", "The example could not be added. Try again.", err)
	}
	s.changed()
	return newProfileDTO(changed), nil
}

func (s *ProfilesService) Delete(ctx context.Context, id string) error {
	if err := s.profiles.Delete(ctx, id); err != nil {
		return s.fail("delete a profile", "The profile could not be deleted. Try again.", err)
	}
	s.changed()
	return nil
}

// Import answers nil when the user closes the dialog, because there is no profile to show.
func (s *ProfilesService) Import(ctx context.Context) (*ProfileDTO, error) {
	const message = "The file could not be read."

	path, err := s.files.ChooseImport()
	if err != nil {
		return nil, s.fail("choose a profile file", message, err)
	}
	if path == "" {
		return nil, nil
	}
	content, err := readProfileFile(path)
	if err != nil {
		return nil, s.fail("import a profile", message, err)
	}
	p, err := profile.Decode(content)
	if err != nil {
		return nil, s.fail("import a profile", message, err)
	}
	created, err := s.add(ctx, p)
	if err != nil {
		return nil, err
	}
	return &created, nil
}

func (s *ProfilesService) Export(ctx context.Context, id string) error {
	const message = "The profile could not be exported. Try again."

	p, err := s.profiles.Fetch(ctx, id)
	if err != nil {
		return s.fail("export a profile", message, err)
	}
	content, err := profile.Encode(p)
	if err != nil {
		return s.fail("export a profile", message, err)
	}
	path, err := s.files.ChooseExport(profileFilename(p.Name))
	if err != nil {
		return s.fail("choose a profile file", message, err)
	}
	if path == "" {
		return nil
	}
	if err := writeProfileFile(path, content); err != nil {
		return s.fail("export a profile", message, err)
	}
	return nil
}

func (s *ProfilesService) fail(operation string, fallback userMessage, err error) error {
	message := profileMessage(err, fallback)
	s.logger.Warn(operation, failureAttrs(s.isDevelopment, message, err)...)
	return message
}

func profileMessage(err error, fallback userMessage) userMessage {
	if invalid, ok := errors.AsType[profile.ErrInvalid](err); ok {
		return userMessage(fmt.Sprintf("This profile is not valid: %s.", invalid.Reason))
	}
	if _, ok := errors.AsType[profile.ErrNewerSchema](err); ok {
		return "This profile comes from a newer version of the app."
	}
	switch {
	case errors.Is(err, profile.ErrUnreadable):
		return "This file is not a profile."
	case errors.Is(err, errFileTooLarge):
		return "This file is too large for a profile."
	case errors.Is(err, profile.ErrNotFound):
		return "This profile no longer exists."
	case errors.Is(err, profile.ErrReadOnly):
		return "Built-in profiles can't be changed. Duplicate it first."
	default:
		return fallback
	}
}

func newProfileDTO(p profile.Profile) ProfileDTO {
	dto := ProfileDTO{
		ID:               p.ID,
		IsBuiltIn:        p.IsBuiltIn,
		Name:             p.Name,
		Description:      p.Description,
		Instructions:     p.Instructions,
		Audience:         p.Audience,
		Formality:        p.Formality,
		DefaultTone:      string(p.DefaultTone),
		DefaultOperation: string(p.DefaultOperation),
		SourceLanguage:   string(p.Languages.Source),
		TargetLanguage:   string(p.Languages.Target),
		Terms:            make([]TermDTO, 0, len(p.Terms)),
		Examples:         make([]ExampleDTO, 0, len(p.Examples)),
		LocalOnly:        p.LocalOnly,
	}
	for _, t := range p.Terms {
		dto.Terms = append(dto.Terms, TermDTO(t))
	}
	for _, e := range p.Examples {
		dto.Examples = append(dto.Examples, ExampleDTO(e))
	}
	return dto
}

func (d ProfileDTO) toProfile() profile.Profile {
	p := profile.Profile{
		ID:               d.ID,
		Name:             d.Name,
		Description:      d.Description,
		Instructions:     d.Instructions,
		Audience:         d.Audience,
		Formality:        d.Formality,
		DefaultTone:      profile.Tone(d.DefaultTone),
		DefaultOperation: profile.Operation(d.DefaultOperation),
		Languages: profile.Languages{
			Source: profile.Language(d.SourceLanguage),
			Target: profile.Language(d.TargetLanguage),
		},
		LocalOnly: d.LocalOnly,
	}
	for _, t := range d.Terms {
		p.Terms = append(p.Terms, profile.Term(t))
	}
	for _, e := range d.Examples {
		p.Examples = append(p.Examples, profile.Example(e))
	}
	return p
}

func newVoice(p profile.Profile) translate.Profile {
	voice := translate.Profile{
		Instructions: p.Instructions,
		Audience:     p.Audience,
		Formality:    p.Formality,
		Source:       translate.Language(p.Languages.Source),
		Target:       translate.Language(p.Languages.Target),
		LocalOnly:    p.LocalOnly,
	}
	for _, t := range p.Terms {
		voice.Terms = append(voice.Terms, translate.Term(t))
	}
	for _, e := range p.Examples {
		voice.Examples = append(voice.Examples, translate.Example(e))
	}
	return voice
}
