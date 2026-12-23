//go:build integration && darwin

package keychain

import (
	"crypto/rand"
	"testing"

	"github.com/stretchr/testify/require"
)

func newTestStore(t *testing.T) Store {
	t.Helper()

	store := New("com.fascari.personaltranslator.test." + rand.Text())
	t.Cleanup(func() {
		require.NoError(t, store.Delete("account-001"))
	})
	return store
}

func TestStore_ShouldSaveReplaceAndDeleteASecret(t *testing.T) {
	store := newTestStore(t)

	require.NoError(t, store.Save("account-001", []byte("first")))
	first, err := store.Fetch("account-001")
	require.NoError(t, err)

	require.NoError(t, store.Save("account-001", []byte("second")))
	second, err := store.Fetch("account-001")
	require.NoError(t, err)

	require.NoError(t, store.Delete("account-001"))
	_, err = store.Fetch("account-001")

	require.Equal(t, []byte("first"), first)
	require.Equal(t, []byte("second"), second)
	require.ErrorIs(t, err, ErrNotFound)
}

func TestStore_ShouldKeepSecretsLargerThanAShellCommandAllows(t *testing.T) {
	store := newTestStore(t)
	secret := make([]byte, 16*1024)
	_, err := rand.Read(secret)
	require.NoError(t, err)

	require.NoError(t, store.Save("account-001", secret))
	got, err := store.Fetch("account-001")

	require.NoError(t, err)
	require.Equal(t, secret, got)
}

func TestStore_Delete_ShouldAcceptAnItemThatDoesNotExist(t *testing.T) {
	store := newTestStore(t)

	require.NoError(t, store.Delete("account-001"))
}
