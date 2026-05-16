package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/dramikei/imago/internal/auth"
	"github.com/dramikei/imago/internal/config"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func newRefreshStore(t *testing.T) *auth.RefreshStore {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return auth.NewRefreshStore(rdb, &config.JWTConfig{RefreshTokenTTL: time.Hour})
}

func TestRefreshIssueConsumeRotate(t *testing.T) {
	s := newRefreshStore(t)
	ctx := context.Background()
	uid := uuid.New()

	tok, chain, err := s.Issue(ctx, uid, "u@e", auth.RoleFree, "")
	require.NoError(t, err)
	require.NotEmpty(t, tok)
	require.NotEmpty(t, chain)

	rec, err := s.Consume(ctx, tok)
	require.NoError(t, err)
	require.Equal(t, uid, rec.UserID)
	require.Equal(t, chain, rec.ChainID)

	// Reuse fails.
	_, err = s.Consume(ctx, tok)
	require.ErrorIs(t, err, auth.ErrRefreshNotFound)

	// Rotate within same chain.
	tok2, chain2, err := s.Issue(ctx, uid, "u@e", auth.RoleFree, chain)
	require.NoError(t, err)
	require.Equal(t, chain, chain2)

	require.NoError(t, s.Revoke(ctx, chain))

	// After chain revoked, the rotated token is also invalid.
	_, err = s.Consume(ctx, tok2)
	require.ErrorIs(t, err, auth.ErrRefreshNotFound)
}
