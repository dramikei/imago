package redisx

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

var ErrConcurrencyExceeded = errors.New("parallel limit exceeded")

// acquireScript bumps a counter capped at `limit`. A 10-minute safety TTL is
// set so a crashed worker can't permanently leak a slot.
//
// KEYS[1] = concurrency key
// ARGV[1] = limit
//
// Returns 1 on success, 0 on rejection.
var acquireScript = redis.NewScript(`
local key = KEYS[1]
local limit = tonumber(ARGV[1])
local n = tonumber(redis.call('INCR', key))
if n == 1 then
  redis.call('EXPIRE', key, 600)
end
if limit >= 0 and n > limit then
  redis.call('DECR', key)
  return 0
end
return 1
`)

type Concurrency struct {
	rdb *redis.Client
}

func NewConcurrency(rdb *redis.Client) *Concurrency { return &Concurrency{rdb: rdb} }

func keyForUser(userID uuid.UUID) string { return "concurrency:user:" + userID.String() }

// Acquire reserves one slot. limit == -1 means unlimited (no-op).
func (c *Concurrency) Acquire(ctx context.Context, userID uuid.UUID, limit int) error {
	if limit < 0 {
		return nil
	}
	res, err := acquireScript.Run(ctx, c.rdb, []string{keyForUser(userID)}, limit).Result()
	if err != nil {
		return err
	}
	n, ok := res.(int64)
	if !ok {
		return errors.New("concurrency: unexpected script return")
	}
	if n == 0 {
		return ErrConcurrencyExceeded
	}
	return nil
}

// Release frees a previously acquired slot. Safe to call with unlimited limit.
func (c *Concurrency) Release(ctx context.Context, userID uuid.UUID) error {
	v, err := c.rdb.Decr(ctx, keyForUser(userID)).Result()
	if err != nil {
		return err
	}
	if v < 0 {
		// Underflow guard: reset to 0 if we somehow over-released.
		return c.rdb.Set(ctx, keyForUser(userID), 0, 0).Err()
	}
	return nil
}
