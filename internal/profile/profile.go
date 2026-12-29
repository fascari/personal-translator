package profile

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

const (
	MaxExamples = 5

	Casual       Tone = "casual"
	Professional Tone = "professional"
	Formal       Tone = "formal"

	Translate Operation = "translate"
	Improve   Operation = "improve"
	Explain   Operation = "explain"

	Portuguese Language = "pt-BR"
	English    Language = "en-US"
)

type (
	Tone      string
	Operation string
	Language  string

	Languages struct {
		Source Language
		Target Language
	}

	// Term is kept as it is when it has no translation, so one list holds both kinds.
	Term struct {
		Text        string
		Translation string
	}

	Example struct {
		Source string
		Result string
	}

	Profile struct {
		ID               string
		IsBuiltIn        bool
		Name             string
		Description      string
		Instructions     string
		Audience         string
		Formality        string
		DefaultTone      Tone
		DefaultOperation Operation
		Languages        Languages
		Terms            []Term
		Examples         []Example
		LocalOnly        bool
	}
)

func (p Profile) withDefaults() Profile {
	p.Name = strings.TrimSpace(p.Name)
	p.DefaultTone = cmp.Or(p.DefaultTone, Casual)
	p.DefaultOperation = cmp.Or(p.DefaultOperation, Translate)
	p.Languages = cmp.Or(p.Languages, Languages{
		Source: Portuguese,
		Target: English,
	})
	return p
}

func (p Profile) examplesWith(e Example, replace *int) []Example {
	isFull := len(p.Examples) == MaxExamples
	if isFull && replace != nil && *replace >= 0 && *replace < MaxExamples {
		return slices.Replace(p.Examples, *replace, *replace+1, e)
	}
	return append(p.Examples, e)
}

func (p Profile) validate() error {
	if p.Name == "" {
		return ErrInvalid{Reason: "it needs a name"}
	}
	if len(p.Examples) > MaxExamples {
		return ErrInvalid{Reason: fmt.Sprintf("it can have at most %d examples", MaxExamples)}
	}
	hasEmptyExample := slices.ContainsFunc(p.Examples, func(e Example) bool {
		return strings.TrimSpace(e.Source) == "" || strings.TrimSpace(e.Result) == ""
	})
	if hasEmptyExample {
		return ErrInvalid{Reason: "each example needs both texts"}
	}
	hasEmptyTerm := slices.ContainsFunc(p.Terms, func(t Term) bool {
		return strings.TrimSpace(t.Text) == ""
	})
	if hasEmptyTerm {
		return ErrInvalid{Reason: "each term needs a text"}
	}
	return p.validateChoices()
}

func (p Profile) validateChoices() error {
	if !slices.Contains([]Tone{Casual, Professional, Formal}, p.DefaultTone) {
		return ErrInvalid{Reason: "its tone is not known"}
	}
	if !slices.Contains([]Operation{Translate, Improve, Explain}, p.DefaultOperation) {
		return ErrInvalid{Reason: "its operation is not known"}
	}
	languages := []Language{Portuguese, English}
	if !slices.Contains(languages, p.Languages.Source) || !slices.Contains(languages, p.Languages.Target) {
		return ErrInvalid{Reason: "one of its languages is not known"}
	}
	if p.Languages.Source == p.Languages.Target {
		return ErrInvalid{Reason: "it needs two different languages"}
	}
	return nil
}
