package profile

import (
	"embed"
	"fmt"
	"slices"
	"strings"
)

const (
	NeutralID = "builtin:neutral"
	DevChatID = "builtin:dev-chat"
)

var (
	//go:embed builtin/*.json
	builtInFiles embed.FS
)

func builtInIDs() []string {
	return []string{NeutralID, DevChatID}
}

func isBuiltInID(id string) bool {
	return slices.Contains(builtInIDs(), id)
}

func readBuiltIn(id string) (Profile, error) {
	document, err := builtInFiles.ReadFile("builtin/" + strings.TrimPrefix(id, "builtin:") + ".json")
	if err != nil {
		return Profile{}, fmt.Errorf("reading the built-in profile %s: %w", id, err)
	}
	p, err := Decode(document)
	if err != nil {
		return Profile{}, fmt.Errorf("reading the built-in profile %s: %w", id, err)
	}
	p.ID = id
	p.IsBuiltIn = true
	return p, nil
}

func readBuiltIns() ([]Profile, error) {
	var profiles []Profile
	for _, id := range builtInIDs() {
		p, err := readBuiltIn(id)
		if err != nil {
			return nil, err
		}
		profiles = append(profiles, p)
	}
	return profiles, nil
}
