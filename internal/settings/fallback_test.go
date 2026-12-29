package settings

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStore_Fallbacks_ShouldKeepTheOrderOfTheUser(t *testing.T) {
	store := openStore(t)
	want := []Fallback{
		{
			Provider: "ollama",
			Model:    "model-b",
		},
		{
			Provider: "chatgpt",
			Model:    "model-a",
		},
	}

	empty, err := store.Fallbacks(t.Context())
	require.NoError(t, err)
	require.NoError(t, store.SaveFallbacks(t.Context(), want))
	got, err := store.Fallbacks(t.Context())
	require.NoError(t, err)
	require.NoError(t, store.SaveFallbacks(t.Context(), nil))
	cleared, err := store.Fallbacks(t.Context())
	require.NoError(t, err)

	require.Empty(t, empty)
	require.Equal(t, want, got)
	require.Empty(t, cleared)
}

func TestStore_Fallbacks_ShouldNotTakeAnUnreadableListForAnEmptyOne(t *testing.T) {
	store := openStore(t)
	require.NoError(t, store.save(t.Context(), fallbacksKey, "["))

	_, err := store.Fallbacks(t.Context())

	require.ErrorContains(t, err, `decoding setting "fallbacks"`)
}
