package translate

import (
	"fmt"
	"slices"
	"strings"
)

const (
	Translate Operation = "translate"
	Improve   Operation = "improve"
	Explain   Operation = "explain"

	Casual       Tone = "casual"
	Professional Tone = "professional"
	Formal       Tone = "formal"
)

type (
	Operation string
	Tone      string

	Request struct {
		Operation Operation
		Tone      Tone
		Source    Language
		Target    Language
		Text      string
		Profile   Profile

		Refinement *Refinement
	}
)

func (r Request) validate() error {
	if strings.TrimSpace(r.Text) == "" {
		return ErrNoText
	}
	if !slices.Contains([]Operation{Translate, Improve, Explain}, r.Operation) {
		return fmt.Errorf("operation %q: %w", r.Operation, ErrInvalidRequest)
	}
	if !slices.Contains([]Tone{Casual, Professional, Formal}, r.Tone) {
		return fmt.Errorf("tone %q: %w", r.Tone, ErrInvalidRequest)
	}
	if r.Refinement != nil {
		if r.Operation == Explain {
			return fmt.Errorf("refining an explanation: %w", ErrInvalidRequest)
		}
		if err := r.Refinement.validate(); err != nil {
			return err
		}
	}
	if r.Operation != Translate {
		return nil
	}
	if r.Source.Name() == "" || r.Target.Name() == "" || r.Source == r.Target {
		return fmt.Errorf("from %q to %q: %w", r.Source, r.Target, ErrInvalidRequest)
	}
	return nil
}

func (r Request) followsProfileLanguages() bool {
	return r.Operation == Translate && r.Source == r.Profile.Source && r.Target == r.Profile.Target
}
