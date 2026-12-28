package connection

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/database"
)

const (
	connectionID001 = "CONN001"
	connectionID002 = "CONN002"
	externalID001   = "oaiapp_001|sub_001"
	externalID002   = "oaiapp_002|sub_002"
)

var (
	createdAt = time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
)

func openStore(t *testing.T, clock *time.Time) Store {
	t.Helper()

	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), "app.db"))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	return NewStore(db, func() time.Time {
		return *clock
	})
}

func connectedChatGPT(id string, externalID string) Connection {
	return Connection{
		ID:           id,
		Provider:     "chatgpt",
		ExternalID:   externalID,
		BillingClass: "subscription",
		Label:        "ana@example.com",
		Status:       "connected",
		Metadata:     []byte(`{"client_id":"oaiapp_001"}`),
		CreatedAt:    createdAt,
		UpdatedAt:    createdAt,
	}
}

func connectedOllama() Connection {
	return Connection{
		ID:           "ollama",
		Provider:     "ollama",
		ExternalID:   "ollama",
		BillingClass: "local",
		Label:        "Ollama",
		Status:       "connected",
		Metadata:     []byte(`{}`),
		CreatedAt:    createdAt,
		UpdatedAt:    createdAt,
	}
}

func TestStore_Save_ShouldUpdateTheSameConnectionInPlace(t *testing.T) {
	clock := createdAt
	store := openStore(t, &clock)
	require.NoError(t, store.Save(t.Context(), connectedChatGPT(connectionID001, externalID001)))

	clock = createdAt.Add(time.Hour)
	changed := connectedChatGPT(connectionID001, externalID001)
	changed.Label = "ana.new@example.com"
	changed.Status = "needs_sign_in"
	changed.Metadata = []byte(`{"client_id":"oaiapp_001","name":"Ana"}`)
	require.NoError(t, store.Save(t.Context(), changed))

	list, err := store.List(t.Context())
	require.NoError(t, err)
	changed.UpdatedAt = clock
	require.Equal(t, []Connection{changed}, list)
}

func TestStore_Save_ShouldRefuseASecondConnectionForOneAccount(t *testing.T) {
	clock := createdAt
	store := openStore(t, &clock)
	first := connectedChatGPT(connectionID001, externalID001)
	require.NoError(t, store.Save(t.Context(), first))

	err := store.Save(t.Context(), connectedChatGPT(connectionID002, externalID001))

	require.ErrorContains(t, err, "UNIQUE")
	list, err := store.List(t.Context())
	require.NoError(t, err)
	require.Equal(t, []Connection{first}, list)
}

func TestStore_Save_ShouldTakeTimestampsFromTheClock(t *testing.T) {
	clock := createdAt
	store := openStore(t, &clock)
	given := connectedChatGPT(connectionID001, externalID001)
	given.CreatedAt = clock.Add(-time.Hour)
	given.UpdatedAt = clock.Add(-time.Minute)

	require.NoError(t, store.Save(t.Context(), given))

	got, err := store.Fetch(t.Context(), connectionID001)
	require.NoError(t, err)
	require.Equal(t, connectedChatGPT(connectionID001, externalID001), got)
}

func TestStore_Fetch_ShouldReturnNotFoundForUnknownID(t *testing.T) {
	clock := createdAt
	store := openStore(t, &clock)

	_, err := store.Fetch(t.Context(), "missing")

	require.ErrorIs(t, err, ErrNotFound)
}

func TestStore_List_ShouldReturnTheOldestConnectionFirst(t *testing.T) {
	clock := createdAt
	store := openStore(t, &clock)
	newer := connectedChatGPT(connectionID001, externalID001)
	require.NoError(t, store.Save(t.Context(), newer))
	clock = createdAt.Add(-time.Hour)
	older := connectedChatGPT(connectionID002, externalID002)
	older.CreatedAt = clock
	older.UpdatedAt = clock
	require.NoError(t, store.Save(t.Context(), older))

	list, err := store.List(t.Context())

	require.NoError(t, err)
	require.Equal(t, []Connection{older, newer}, list)
}

func TestStore_FetchByProvider_ShouldReturnTheOldestConnectionOfAProvider(t *testing.T) {
	clock := createdAt
	store := openStore(t, &clock)
	require.NoError(t, store.Save(t.Context(), connectedOllama()))
	require.NoError(t, store.Save(t.Context(), connectedChatGPT(connectionID001, externalID001)))
	clock = createdAt.Add(time.Hour)
	require.NoError(t, store.Save(t.Context(), connectedChatGPT(connectionID002, externalID002)))

	got, err := store.FetchByProvider(t.Context(), "chatgpt")

	require.NoError(t, err)
	require.Equal(t, connectedChatGPT(connectionID001, externalID001), got)
}

func TestStore_FetchByProvider_ShouldReturnNotFoundForAnUnusedProvider(t *testing.T) {
	clock := createdAt
	store := openStore(t, &clock)
	require.NoError(t, store.Save(t.Context(), connectedOllama()))

	_, err := store.FetchByProvider(t.Context(), "chatgpt")

	require.ErrorIs(t, err, ErrNotFound)
}

func TestStore_Delete_ShouldRemoveOnlyOneConnection(t *testing.T) {
	clock := createdAt
	store := openStore(t, &clock)
	require.NoError(t, store.Save(t.Context(), connectedOllama()))
	require.NoError(t, store.Save(t.Context(), connectedChatGPT(connectionID001, externalID001)))

	require.NoError(t, store.Delete(t.Context(), "ollama"))

	list, err := store.List(t.Context())
	require.NoError(t, err)
	require.Equal(t, []Connection{connectedChatGPT(connectionID001, externalID001)}, list)
}

func TestStore_SaveModel_ShouldKeepTheModelOfOneConnection(t *testing.T) {
	clock := createdAt
	store := openStore(t, &clock)
	require.NoError(t, store.Save(t.Context(), connectedOllama()))
	require.NoError(t, store.Save(t.Context(), connectedChatGPT(connectionID001, externalID001)))

	clock = createdAt.Add(time.Hour)
	require.NoError(t, store.SaveModel(t.Context(), connectionID001, "model-b"))
	require.NoError(t, store.Save(t.Context(), connectedChatGPT(connectionID001, externalID001)))

	chosen := connectedChatGPT(connectionID001, externalID001)
	chosen.Model = "model-b"
	chosen.UpdatedAt = clock
	list, err := store.List(t.Context())
	require.NoError(t, err)
	require.Equal(t, []Connection{chosen, connectedOllama()}, list)
}

func TestStore_SaveModel_ShouldReturnNotFoundForUnknownID(t *testing.T) {
	clock := createdAt
	store := openStore(t, &clock)

	err := store.SaveModel(t.Context(), "CONN404", "model-b")

	require.ErrorIs(t, err, ErrNotFound)
}
