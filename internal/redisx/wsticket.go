package redisx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

var ErrTicketNotFound = errors.New("ticket not found or expired")

type Ticket struct {
	UserID uuid.UUID `json:"user_id"`
	JobID  uuid.UUID `json:"job_id"`
}

type TicketStore struct {
	rdb *redis.Client
	ttl time.Duration
}

func NewTicketStore(rdb *redis.Client, ttl time.Duration) *TicketStore {
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	return &TicketStore{rdb: rdb, ttl: ttl}
}

func (s *TicketStore) Issue(ctx context.Context, userID, jobID uuid.UUID) (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(b)
	body, _ := json.Marshal(Ticket{UserID: userID, JobID: jobID})
	if err := s.rdb.Set(ctx, "wsticket:"+tok, body, s.ttl).Err(); err != nil {
		return "", err
	}
	return tok, nil
}

func (s *TicketStore) Consume(ctx context.Context, tok string) (*Ticket, error) {
	raw, err := s.rdb.GetDel(ctx, "wsticket:"+tok).Result()
	if err == redis.Nil {
		return nil, ErrTicketNotFound
	}
	if err != nil {
		return nil, err
	}
	var t Ticket
	if err := json.Unmarshal([]byte(raw), &t); err != nil {
		return nil, err
	}
	return &t, nil
}
