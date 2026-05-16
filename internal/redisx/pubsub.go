package redisx

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type ProgressEvent struct {
	JobID   uuid.UUID `json:"job_id"`
	Stage   string    `json:"stage"`
	Percent int       `json:"percent"`
	Error   string    `json:"error,omitempty"`
	TS      int64     `json:"ts"`
}

type Progress struct {
	rdb *redis.Client
}

func NewProgress(rdb *redis.Client) *Progress { return &Progress{rdb: rdb} }

func progressChannel(jobID uuid.UUID) string { return "progress:" + jobID.String() }

func (p *Progress) Publish(ctx context.Context, ev ProgressEvent) error {
	body, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	return p.rdb.Publish(ctx, progressChannel(ev.JobID), body).Err()
}

func (p *Progress) Subscribe(ctx context.Context, jobID uuid.UUID) *redis.PubSub {
	return p.rdb.Subscribe(ctx, progressChannel(jobID))
}
