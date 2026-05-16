package auth_test

import (
	"testing"

	"github.com/dramikei/imago/internal/auth"
	"github.com/stretchr/testify/require"
)

func TestRoleParse(t *testing.T) {
	for _, s := range []string{"free", "paid", "admin"} {
		r, err := auth.ParseRole(s)
		require.NoError(t, err)
		require.True(t, r.Valid())
	}
	_, err := auth.ParseRole("superuser")
	require.ErrorIs(t, err, auth.ErrInvalidRole)
}

func TestRoleIn(t *testing.T) {
	require.True(t, auth.RoleAdmin.In(auth.RoleAdmin, auth.RolePaid))
	require.False(t, auth.RoleFree.In(auth.RoleAdmin, auth.RolePaid))
	require.True(t, auth.RoleFree.In(auth.RoleFree, auth.RolePaid, auth.RoleAdmin))
}
