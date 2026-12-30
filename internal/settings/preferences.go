package settings

const (
	displayNameKey    = "display_name"
	ollamaAddressKey  = "ollama_address"
	activeProviderKey = "active_provider"
	activeProfileKey  = "active_profile"
	historyKey        = "history"
	retentionKey      = "history_retention"
	updateChecksKey   = "update_checks"

	HistoryOn  HistoryChoice = "on"
	HistoryOff HistoryChoice = "off"

	updateChecksOn  = "on"
	updateChecksOff = "off"
)

type (
	HistoryChoice string

	Preferences struct {
		DisplayName    string
		OllamaAddress  string
		ActiveProvider string
		ActiveProfile  string

		History          HistoryChoice
		HistoryRetention string

		SkipsUpdateChecks bool
	}
)
