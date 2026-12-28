package connection

import (
	"encoding/json"
	"time"
)

const (
	ProviderChatGPT Provider = "chatgpt"
	ProviderOllama  Provider = "ollama"

	BillingSubscription BillingClass = "subscription"
	BillingLocal        BillingClass = "local"

	StatusConnected   Status = "connected"
	StatusNeedsSignIn Status = "needs_sign_in"
)

type (
	Provider     string
	BillingClass string
	Status       string

	Connection struct {
		ID           string
		Provider     Provider
		ExternalID   string
		BillingClass BillingClass
		Label        string
		Status       Status
		Metadata     json.RawMessage
		Model        string
		CreatedAt    time.Time
		UpdatedAt    time.Time
	}
)
