package translate

import (
	_ "embed"
	"fmt"
	"regexp"
	"strings"
	"text/template"
)

const (
	inputTag = "text_to_transform"
)

var (
	//go:embed templates/v1.tmpl
	instructionsV1 string
)

type (
	Prompt struct {
		Model        string
		Instructions string
		Input        string
	}
)

func newPrompt(req Request) (Prompt, error) {
	tmpl, err := template.New("v1").Parse(instructionsV1)
	if err != nil {
		return Prompt{}, fmt.Errorf("parsing the prompt template: %w", err)
	}
	var instructions strings.Builder
	if err := tmpl.Execute(&instructions, req); err != nil {
		return Prompt{}, fmt.Errorf("filling the prompt template: %w", err)
	}
	return Prompt{
		Instructions: strings.TrimSpace(instructions.String()),
		Input:        "<" + inputTag + ">\n" + escapeInputTag(req.Text) + "\n</" + inputTag + ">",
	}, nil
}

// escapeInputTag changes only our own tag, so the text cannot end its block
// and any other markup reaches the model as the user wrote it.
func escapeInputTag(text string) string {
	tag := regexp.MustCompile(`(?i)<(\s*/?\s*` + inputTag + `\b)`)
	return tag.ReplaceAllString(text, "&lt;$1")
}
