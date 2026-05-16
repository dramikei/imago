package auth_test

import (
	"testing"
	"time"

	"github.com/dramikei/imago/internal/auth"
	"github.com/dramikei/imago/internal/config"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func testJWTConfig() *config.JWTConfig {
	return &config.JWTConfig{
		Secret:         "super-secret-test-key",
		Issuer:         "imago-test",
		AccessTokenTTL: 5 * time.Minute,
	}
}

func TestJWTRoundTrip(t *testing.T) {
	mgr := auth.NewJWTManager(testJWTConfig())
	uid := uuid.New()
	tok, err := mgr.Issue(uid, "alice@example.com", auth.RolePaid)
	require.NoError(t, err)
	require.NotEmpty(t, tok)

	claims, err := mgr.Parse(tok)
	require.NoError(t, err)
	require.Equal(t, uid, claims.UserID)
	require.Equal(t, "alice@example.com", claims.Email)
	require.Equal(t, auth.RolePaid, claims.Role)
}

func TestJWTWrongSecretRejected(t *testing.T) {
	mgr := auth.NewJWTManager(testJWTConfig())
	tok, err := mgr.Issue(uuid.New(), "x@x", auth.RoleFree)
	require.NoError(t, err)

	other := auth.NewJWTManager(&config.JWTConfig{
		Secret:         "different-secret",
		Issuer:         "imago-test",
		AccessTokenTTL: time.Minute,
	})
	_, err = other.Parse(tok)
	require.ErrorIs(t, err, auth.ErrInvalidToken)
}

func TestJWTExpired(t *testing.T) {
	mgr := auth.NewJWTManager(&config.JWTConfig{
		Secret:         "k",
		Issuer:         "imago-test",
		AccessTokenTTL: -time.Minute, // already expired
	})
	tok, err := mgr.Issue(uuid.New(), "e@e", auth.RoleFree)
	require.NoError(t, err)
	_, err = mgr.Parse(tok)
	require.ErrorIs(t, err, auth.ErrInvalidToken)
}
