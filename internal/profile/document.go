package profile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

const (
	schemaVersion = 1
)

type (
	document struct {
		SchemaVersion    int               `json:"schemaVersion"`
		Name             string            `json:"name"`
		Description      string            `json:"description"`
		Instructions     string            `json:"instructions"`
		Audience         string            `json:"audience"`
		Formality        string            `json:"formality"`
		DefaultTone      Tone              `json:"defaultTone"`
		DefaultOperation Operation         `json:"defaultOperation"`
		Languages        languagesDocument `json:"languages"`
		Terms            []termDocument    `json:"terms"`
		Examples         []exampleDocument `json:"examples"`
		LocalOnly        bool              `json:"localOnly"`
	}

	languagesDocument struct {
		Source Language `json:"source"`
		Target Language `json:"target"`
	}

	termDocument struct {
		Text        string `json:"text"`
		Translation string `json:"translation"`
	}

	exampleDocument struct {
		Source string `json:"source"`
		Result string `json:"result"`
	}
)

func Encode(p Profile) ([]byte, error) {
	doc := document{
		SchemaVersion:    schemaVersion,
		Name:             p.Name,
		Description:      p.Description,
		Instructions:     p.Instructions,
		Audience:         p.Audience,
		Formality:        p.Formality,
		DefaultTone:      p.DefaultTone,
		DefaultOperation: p.DefaultOperation,
		Languages:        languagesDocument(p.Languages),
		Terms:            make([]termDocument, 0, len(p.Terms)),
		Examples:         make([]exampleDocument, 0, len(p.Examples)),
		LocalOnly:        p.LocalOnly,
	}
	for _, t := range p.Terms {
		doc.Terms = append(doc.Terms, termDocument(t))
	}
	for _, e := range p.Examples {
		doc.Examples = append(doc.Examples, exampleDocument(e))
	}

	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(doc); err != nil {
		return nil, fmt.Errorf("encoding a profile: %w", err)
	}
	return encoded.Bytes(), nil
}

// Decode never quotes the document in its error, because it holds the user's own texts.
func Decode(encoded []byte) (Profile, error) {
	var header struct {
		SchemaVersion int `json:"schemaVersion"`
	}
	if json.Unmarshal(encoded, &header) != nil || header.SchemaVersion < 1 {
		return Profile{}, fmt.Errorf("decoding a profile: %w", ErrUnreadable)
	}
	if header.SchemaVersion > schemaVersion {
		return Profile{}, fmt.Errorf("decoding a profile: %w", ErrNewerSchema{
			Found: header.SchemaVersion,
			Known: schemaVersion,
		})
	}

	var doc document
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&doc) != nil || !errors.Is(decoder.Decode(&struct{}{}), io.EOF) {
		return Profile{}, fmt.Errorf("decoding a profile: %w", ErrUnreadable)
	}
	p := newProfile(doc).withDefaults()
	if err := p.validate(); err != nil {
		return Profile{}, fmt.Errorf("decoding a profile: %w", err)
	}
	return p, nil
}

func newProfile(doc document) Profile {
	p := Profile{
		Name:             doc.Name,
		Description:      doc.Description,
		Instructions:     doc.Instructions,
		Audience:         doc.Audience,
		Formality:        doc.Formality,
		DefaultTone:      doc.DefaultTone,
		DefaultOperation: doc.DefaultOperation,
		Languages:        Languages(doc.Languages),
		LocalOnly:        doc.LocalOnly,
	}
	for _, t := range doc.Terms {
		p.Terms = append(p.Terms, Term(t))
	}
	for _, e := range doc.Examples {
		p.Examples = append(p.Examples, Example(e))
	}
	return p
}
