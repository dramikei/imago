package redisx

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

var ErrQuotaExceeded = errors.New("daily quota exceeded")

// rollingQuotaScript implements an atomic rolling-24h quota counter.
//
// KEYS[1] = quota key (e.g. "quota:user:<uuid>")
// ARGV[1] = now (unix ms)
// ARGV[2] = window ms (e.g. 86400000)
// ARGV[3] = limit (-1 = unlimited)
// ARGV[4] = member (job id)
//
// Returns {count_after, remaining}. If pre-add count >= limit, returns {-1, 0}
// and does NOT add the entry.
var rollingQuotaScript = redis.NewScript(`
local key = KEYS[1]
local now = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local limit = tonumber(ARGV[3])
local member = ARGV[4]

redis.call('ZREMRANGEBYSCORE', key, '-inf', now - window)
local count = tonumber(redis.call('ZCARD', key))

if limit >= 0 and count >= limit then
  return {-1, 0}
end

redis.call('ZADD', key, now, member)
redis.call('PEXPIRE', key, window)
local remaining
if limit < 0 then remaining = -1 else remaining = limit - (count + 1) end
return {count + 1, remaining}
`)

type QuotaResult struct {
	Used      int
	Remaining int // -1 if unlimited
}

type Quota struct {
	rdb *redis.Client
}

func NewQuota(rdb *redis.Client) *Quota { return &Quota{rdb: rdb} }

// CheckAndRecord enforces rolling 24h quota. limit == -1 means unlimited.
func (q *Quota) CheckAndRecord(ctx context.Context, userID uuid.UUID, limit int, jobID uuid.UUID) (QuotaResult, error) {
	if limit < 0 {
		return QuotaResult{Used: 0, Remaining: -1}, nil
	}
	key := "quota:user:" + userID.String()
	now := time.Now().UnixMilli()
	window := int64(24 * time.Hour / time.Millisecond)
	res, err := rollingQuotaScript.Run(ctx, q.rdb, []string{key}, now, window, limit, jobID.String()).Result()
	if err != nil {
		return QuotaResult{}, err
	}
	pair, ok := res.([]any)
	if !ok || len(pair) != 2 {
		return QuotaResult{}, errors.New("quota: unexpected script return")
	}
	used, _ := pair[0].(int64)
	remaining, _ := pair[1].(int64)
	if used < 0 {
		return QuotaResult{}, ErrQuotaExceeded
	}
	return QuotaResult{Used: int(used), Remaining: int(remaining)}, nil
}

// Current returns the count of entries in the rolling window without modifying it.
func (q *Quota) Current(ctx context.Context, userID uuid.UUID) (int, error) {
	key := "quota:user:" + userID.String()
	now := time.Now().UnixMilli()
	window := int64(24 * time.Hour / time.Millisecond)
	if err := q.rdb.ZRemRangeByScore(ctx, key, "-inf", strconv.FormatInt(now-window, 10)).Err(); err != nil {
		return 0, err
	}
	n, err := q.rdb.ZCard(ctx, key).Result()
	if err != nil {
		return 0, err
	}
	return int(n), nil
}
