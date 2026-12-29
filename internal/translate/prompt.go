package translate

import (
	"embed"
	"fmt"
	"regexp"
	"strings"
	"text/template"
)

const (
	sourceTag = "text_to_transform"
)

var (
	//go:embed templates/v3
	templatesV3 embed.FS
)

type (
	Prompt struct {
		Model        string
		ExactModel   bool
		Instructions string
		Input        string
		LocalOnly    bool
	}

	promptData struct {
		Tone           Tone
		Source         string
		Target         string
		NativeLanguage string
		Profile        Profile
		KeptTerms      []string
		PreferredTerms []Term
		Examples       []Example
		IsRefinement   bool
	}
)

func newPrompt(req Request) (Prompt, error) {
	tmpl, err := template.ParseFS(templatesV3, "templates/v3/*.tmpl")
	if err != nil {
		return Prompt{}, fmt.Errorf("parsing the prompt templates: %w", err)
	}
	var instructions strings.Builder
	if err := tmpl.ExecuteTemplate(&instructions, string(req.Operation)+".tmpl", newPromptData(req)); err != nil {
		return Prompt{}, fmt.Errorf("filling the prompt template: %w", err)
	}
	return Prompt{
		Instructions: strings.TrimSpace(instructions.String()),
		Input:        newInput(req),
		LocalOnly:    req.Profile.LocalOnly,
	}, nil
}

func newInput(req Request) string {
	if req.Refinement != nil {
		return req.Refinement.input(req.Text)
	}
	return block(sourceTag, req.Text, sourceTag)
}

func newPromptData(req Request) promptData {
	data := promptData{
		Tone:           req.Tone,
		Source:         req.Source.Name(),
		Target:         req.Target.Name(),
		NativeLanguage: req.Profile.Source.Name(),
		Profile:        req.Profile,
		IsRefinement:   req.Refinement != nil,
	}
	for _, term := range req.Profile.Terms {
		if term.Translation == "" {
			data.KeptTerms = append(data.KeptTerms, term.Text)
			continue
		}
		if req.followsProfileLanguages() {
			data.PreferredTerms = append(data.PreferredTerms, term)
		}
	}
	if req.followsProfileLanguages() {
		data.Examples = req.Profile.Examples
	}
	return data
}

// block changes only our own tags in the text, so it cannot end its block or open another one,
// and any other markup reaches the model as the user wrote it.
func block(tag, text string, ownTags ...string) string {
	own := regexp.MustCompile(`(?i)<(\s*/?\s*(?:` + strings.Join(ownTags, "|") + `)\b)`)
	return "<" + tag + ">\n" + own.ReplaceAllString(text, "&lt;$1") + "\n</" + tag + ">"
}
