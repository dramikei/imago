package redisx_test

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/dramikei/imago/internal/redisx"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func newMini(t *testing.T) (*redis.Client, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb, mr
}

func TestQuotaAllowsUpToLimit(t *testing.T) {
	rdb, _ := newMini(t)
	q := redisx.NewQuota(rdb)
	ctx := context.Background()
	uid := uuid.New()
	for i := 0; i < 5; i++ {
		res, err := q.CheckAndRecord(ctx, uid, 5, uuid.New())
		require.NoError(t, err)
		require.Equal(t, i+1, res.Used)
	}
	_, err := q.CheckAndRecord(ctx, uid, 5, uuid.New())
	require.ErrorIs(t, err, redisx.ErrQuotaExceeded)
}

func TestQuotaUnlimitedSkipsScript(t *testing.T) {
	rdb, _ := newMini(t)
	q := redisx.NewQuota(rdb)
	for i := 0; i < 50; i++ {
		_, err := q.CheckAndRecord(context.Background(), uuid.New(), -1, uuid.New())
		require.NoError(t, err)
	}
}

func TestConcurrencyCap(t *testing.T) {
	rdb, _ := newMini(t)
	c := redisx.NewConcurrency(rdb)
	ctx := context.Background()
	uid := uuid.New()
	require.NoError(t, c.Acquire(ctx, uid, 2))
	require.NoError(t, c.Acquire(ctx, uid, 2))
	require.ErrorIs(t, c.Acquire(ctx, uid, 2), redisx.ErrConcurrencyExceeded)

	require.NoError(t, c.Release(ctx, uid))
	require.NoError(t, c.Acquire(ctx, uid, 2))
}

func TestConcurrencyUnlimited(t *testing.T) {
	rdb, _ := newMini(t)
	c := redisx.NewConcurrency(rdb)
	for i := 0; i < 100; i++ {
		require.NoError(t, c.Acquire(context.Background(), uuid.New(), -1))
	}
}
