package translate

import (
	"embed"
	"fmt"
	"regexp"
	"strings"
	"text/template"
)

const (
	inputTag = "text_to_transform"
)

var (
	//go:embed templates/v2
	templatesV2 embed.FS
)

type (
	Prompt struct {
		Model        string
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
	}
)

func newPrompt(req Request) (Prompt, error) {
	tmpl, err := template.ParseFS(templatesV2, "templates/v2/*.tmpl")
	if err != nil {
		return Prompt{}, fmt.Errorf("parsing the prompt templates: %w", err)
	}
	var instructions strings.Builder
	if err := tmpl.ExecuteTemplate(&instructions, string(req.Operation)+".tmpl", newPromptData(req)); err != nil {
		return Prompt{}, fmt.Errorf("filling the prompt template: %w", err)
	}
	return Prompt{
		Instructions: strings.TrimSpace(instructions.String()),
		Input:        "<" + inputTag + ">\n" + escapeInputTag(req.Text) + "\n</" + inputTag + ">",
		LocalOnly:    req.Profile.LocalOnly,
	}, nil
}

func newPromptData(req Request) promptData {
	data := promptData{
		Tone:           req.Tone,
		Source:         req.Source.Name(),
		Target:         req.Target.Name(),
		NativeLanguage: req.Profile.Source.Name(),
		Profile:        req.Profile,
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

// escapeInputTag changes only our own tag, so the text cannot end its block
// and any other markup reaches the model as the user wrote it.
func escapeInputTag(text string) string {
	tag := regexp.MustCompile(`(?i)<(\s*/?\s*` + inputTag + `\b)`)
	return tag.ReplaceAllString(text, "&lt;$1")
}
