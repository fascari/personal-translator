package translate

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	MaxInstruction = 300

	previousTag   = "previous_result"
	refinementTag = "refinement"
)

type (
	Refinement struct {
		Previous    string
		Instruction string
	}
)

func (r Refinement) validate() error {
	if strings.TrimSpace(r.Previous) == "" || strings.TrimSpace(r.Instruction) == "" {
		return fmt.Errorf("a refinement without both texts: %w", ErrInvalidRequest)
	}
	if length := utf8.RuneCountInString(r.Instruction); length > MaxInstruction {
		return fmt.Errorf("a refinement of %d characters: %w", length, ErrLongInstruction)
	}
	return nil
}

// input escapes all three tags in each text, because the source could otherwise open a block that asks for a change.
func (r Refinement) input(source string) string {
	tags := []string{sourceTag, previousTag, refinementTag}
	return strings.Join([]string{
		block(sourceTag, source, tags...),
		block(previousTag, r.Previous, tags...),
		block(refinementTag, r.Instruction, tags...),
	}, "\n\n")
}
