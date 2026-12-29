package settings

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStore_WindowFrame_ShouldReturnTheLastOneSaved(t *testing.T) {
	store := openStore(t)
	want := WindowFrame{
		X:      -1200,
		Y:      40,
		Width:  800,
		Height: 640,
	}

	_, missing := store.WindowFrame(t.Context())
	require.NoError(t, store.SaveWindowFrame(t.Context(), WindowFrame{Width: 1}))
	require.NoError(t, store.SaveWindowFrame(t.Context(), want))
	got, err := store.WindowFrame(t.Context())

	require.ErrorIs(t, missing, ErrNotSaved)
	require.NoError(t, err)
	require.Equal(t, want, got)
}
