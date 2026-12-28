package settings

const (
	displayNameKey    = "display_name"
	ollamaAddressKey  = "ollama_address"
	activeProviderKey = "active_provider"
)

type (
	Preferences struct {
		DisplayName    string
		OllamaAddress  string
		ActiveProvider string
	}
)
