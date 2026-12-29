package translate

const (
	Portuguese Language = "pt-BR"
	English    Language = "en-US"
)

type (
	Language string

	Term struct {
		Text        string
		Translation string
	}

	Example struct {
		Source string
		Result string
	}

	// Profile names the languages of its examples, because they mislead in the other direction.
	Profile struct {
		Instructions string
		Audience     string
		Formality    string
		Source       Language
		Target       Language
		Terms        []Term
		Examples     []Example
		LocalOnly    bool
	}
)

func (l Language) Name() string {
	switch l {
	case Portuguese:
		return "Brazilian Portuguese"
	case English:
		return "American English"
	default:
		return ""
	}
}
