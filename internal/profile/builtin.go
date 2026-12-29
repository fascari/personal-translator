package profile

import (
	_ "embed"
	"fmt"
)

const (
	NeutralID = "builtin:neutral"
)

var (
	//go:embed builtin/neutral.json
	neutralDocument []byte
)

func neutral() (Profile, error) {
	p, err := Decode(neutralDocument)
	if err != nil {
		return Profile{}, fmt.Errorf("reading the built-in profile: %w", err)
	}
	p.ID = NeutralID
	p.IsBuiltIn = true
	return p, nil
}
