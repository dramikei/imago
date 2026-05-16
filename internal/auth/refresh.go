package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/dramikei/imago/internal/config"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

var (
	ErrRefreshNotFound = errors.New("refresh token not found or revoked")
	ErrRefreshReuse    = errors.New("refresh token reuse detected")
)

const (
	refreshPrefix = "refresh:"
	chainPrefix   = "refresh_chain:"
)

type refreshRecord struct {
	UserID    uuid.UUID `json:"user_id"`
	Email     string    `json:"email"`
	Role      Role      `json:"role"`
	ChainID   string    `json:"chain_id"`
	ExpiresAt time.Time `json:"expires_at"`
}

type RefreshStore struct {
	rdb *redis.Client
	ttl time.Duration
}

func NewRefreshStore(rdb *redis.Client, cfg *config.JWTConfig) *RefreshStore {
	return &RefreshStore{rdb: rdb, ttl: cfg.RefreshTokenTTL}
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Issue creates a new refresh token, optionally bound to an existing chain
// (passed for rotation). Returns the opaque token string and the chain ID.
func (s *RefreshStore) Issue(ctx context.Context, userID uuid.UUID, email string, role Role, chainID string) (string, string, error) {
	tok, err := randomToken()
	if err != nil {
		return "", "", fmt.Errorf("random: %w", err)
	}
	if chainID == "" {
		chainID = uuid.NewString()
	}
	rec := refreshRecord{
		UserID:    userID,
		Email:     email,
		Role:      role,
		ChainID:   chainID,
		ExpiresAt: time.Now().Add(s.ttl),
	}
	body, err := json.Marshal(rec)
	if err != nil {
		return "", "", err
	}
	pipe := s.rdb.TxPipeline()
	pipe.Set(ctx, refreshPrefix+tok, body, s.ttl)
	pipe.Set(ctx, chainPrefix+chainID, "active", s.ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return "", "", err
	}
	return tok, chainID, nil
}

// Consume validates a refresh token and atomically deletes it. If the chain
// has been revoked (e.g. previous reuse detection), the call fails.
func (s *RefreshStore) Consume(ctx context.Context, tok string) (*refreshRecord, error) {
	raw, err := s.rdb.GetDel(ctx, refreshPrefix+tok).Result()
	if err == redis.Nil {
		return nil, ErrRefreshNotFound
	}
	if err != nil {
		return nil, err
	}
	var rec refreshRecord
	if err := json.Unmarshal([]byte(raw), &rec); err != nil {
		return nil, err
	}
	status, err := s.rdb.Get(ctx, chainPrefix+rec.ChainID).Result()
	if err == redis.Nil || status != "active" {
		// Chain was revoked or expired.
		return nil, ErrRefreshNotFound
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

// Revoke removes the chain marker, invalidating all refresh tokens issued
// against that chain (used on logout or detected reuse).
func (s *RefreshStore) Revoke(ctx context.Context, chainID string) error {
	if chainID == "" {
		return nil
	}
	return s.rdb.Del(ctx, chainPrefix+chainID).Err()
}

// RevokeByToken is a convenience that consumes the token and then revokes the
// chain. Use this on /auth/logout — even if the token is already consumed,
// the chain is killed so any rotation racing the logout fails.
func (s *RefreshStore) RevokeByToken(ctx context.Context, tok string) error {
	rec, err := s.Consume(ctx, tok)
	if err != nil && !errors.Is(err, ErrRefreshNotFound) {
		return err
	}
	if rec != nil {
		return s.Revoke(ctx, rec.ChainID)
	}
	return nil
}
