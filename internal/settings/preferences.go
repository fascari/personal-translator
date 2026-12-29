package settings

const (
	displayNameKey    = "display_name"
	ollamaAddressKey  = "ollama_address"
	activeProviderKey = "active_provider"
	activeProfileKey  = "active_profile"
)

type (
	Preferences struct {
		DisplayName    string
		OllamaAddress  string
		ActiveProvider string
		ActiveProfile  string
	}
)
