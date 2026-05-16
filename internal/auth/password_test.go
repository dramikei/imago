package auth_test

import (
	"testing"

	"github.com/dramikei/imago/internal/auth"
	"github.com/stretchr/testify/require"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := auth.HashPassword("correct-horse-battery-staple")
	require.NoError(t, err)
	require.NotEmpty(t, hash)

	require.NoError(t, auth.VerifyPassword(hash, "correct-horse-battery-staple"))
	require.Error(t, auth.VerifyPassword(hash, "wrong"))
}

func TestHashPasswordProducesDifferentSalts(t *testing.T) {
	a, err := auth.HashPassword("same-password")
	require.NoError(t, err)
	b, err := auth.HashPassword("same-password")
	require.NoError(t, err)
	require.NotEqual(t, a, b, "bcrypt should salt each hash differently")
}
