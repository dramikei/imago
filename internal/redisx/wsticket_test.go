package redisx_test

import (
	"context"
	"testing"
	"time"

	"github.com/dramikei/imago/internal/redisx"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestTicketRoundTrip(t *testing.T) {
	rdb, _ := newMini(t)
	store := redisx.NewTicketStore(rdb, 10*time.Second)
	ctx := context.Background()
	userID, jobID := uuid.New(), uuid.New()
	tok, err := store.Issue(ctx, userID, jobID)
	require.NoError(t, err)
	require.NotEmpty(t, tok)

	got, err := store.Consume(ctx, tok)
	require.NoError(t, err)
	require.Equal(t, userID, got.UserID)
	require.Equal(t, jobID, got.JobID)

	// Single use.
	_, err = store.Consume(ctx, tok)
	require.ErrorIs(t, err, redisx.ErrTicketNotFound)
}
