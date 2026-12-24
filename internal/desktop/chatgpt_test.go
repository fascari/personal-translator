package desktop

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/database"
	"github.com/fascari/personal-translator/internal/keychain/keychaintest"
	"github.com/fascari/personal-translator/internal/openai"
)

var (
	savedAt = time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
)

func openConnections(t *testing.T) connection.Store {
	t.Helper()

	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), databaseFile))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})
	return connection.NewStore(db, func() time.Time {
		return savedAt
	})
}

func chatGPTAccount() openai.Record {
	return openai.Record{
		ID:         "CONN001",
		ExternalID: "oaiapp_001|user_001",
		Label:      "ana@example.com",
		Metadata:   []byte(`{"client_id":"oaiapp_001"}`),
	}
}

func ollamaConnection() connection.Connection {
	return connection.Connection{
		ID:           "CONN002",
		Provider:     "ollama",
		ExternalID:   "127.0.0.1:11434",
		BillingClass: "local",
		Label:        "Ollama",
		Status:       "connected",
		Metadata:     []byte(`{}`),
	}
}

func TestChatGPTRecords_Save_ShouldStoreASubscriptionConnection(t *testing.T) {
	tests := []struct {
		name        string
		needsSignIn bool
		wantStatus  connection.Status
	}{
		{
			name:        "should store a usable account as connected",
			needsSignIn: false,
			wantStatus:  "connected",
		},
		{
			name:        "should store an account that needs sign-in",
			needsSignIn: true,
			wantStatus:  "needs_sign_in",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := openConnections(t)
			records := chatGPTRecords{store: store}
			account := chatGPTAccount()
			account.NeedsSignIn = tt.needsSignIn

			require.NoError(t, records.Save(t.Context(), account))

			stored, err := store.Fetch(t.Context(), "CONN001")
			require.NoError(t, err)
			require.Equal(t, connection.Connection{
				ID:           "CONN001",
				Provider:     "chatgpt",
				ExternalID:   "oaiapp_001|user_001",
				BillingClass: "subscription",
				Label:        "ana@example.com",
				Status:       tt.wantStatus,
				Metadata:     []byte(`{"client_id":"oaiapp_001"}`),
				CreatedAt:    savedAt,
				UpdatedAt:    savedAt,
			}, stored)
			fetched, err := records.Fetch(t.Context(), "CONN001")
			require.NoError(t, err)
			require.Equal(t, account, fetched)
		})
	}
}

func TestChatGPTRecords_ShouldLeaveOtherProvidersOut(t *testing.T) {
	store := openConnections(t)
	records := chatGPTRecords{store: store}
	require.NoError(t, store.Save(t.Context(), ollamaConnection()))
	require.NoError(t, records.Save(t.Context(), chatGPTAccount()))

	listed, err := records.List(t.Context())
	require.NoError(t, err)
	_, fetchErr := records.Fetch(t.Context(), "CONN002")

	require.Equal(t, []openai.Record{chatGPTAccount()}, listed)
	require.ErrorIs(t, fetchErr, openai.ErrNotFound)
}

func TestChatGPTRecords_Fetch_ShouldReturnNotFoundForUnknownID(t *testing.T) {
	records := chatGPTRecords{store: openConnections(t)}

	_, err := records.Fetch(t.Context(), "missing")

	require.ErrorIs(t, err, openai.ErrNotFound)
}

func TestChatGPTSecrets_Fetch_ShouldReturnNotFoundForUnknownID(t *testing.T) {
	secrets := chatGPTSecrets{Secrets: keychaintest.NewMemory()}
	require.NoError(t, secrets.Save("CONN001", []byte("secret")))

	saved, err := secrets.Fetch("CONN001")
	require.NoError(t, err)
	_, missingErr := secrets.Fetch("missing")

	require.Equal(t, []byte("secret"), saved)
	require.ErrorIs(t, missingErr, openai.ErrNotFound)
}

func TestChatGPTRecords_List_ShouldNotTrustAnUnknownStatus(t *testing.T) {
	store := openConnections(t)
	records := chatGPTRecords{store: store}
	require.NoError(t, records.Save(t.Context(), chatGPTAccount()))
	stored, err := store.Fetch(t.Context(), "CONN001")
	require.NoError(t, err)
	stored.Status = "paused"
	require.NoError(t, store.Save(t.Context(), stored))

	listed, err := records.List(t.Context())

	require.NoError(t, err)
	want := chatGPTAccount()
	want.NeedsSignIn = true
	require.Equal(t, []openai.Record{want}, listed)
}
