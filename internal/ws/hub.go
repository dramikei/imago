// Package ws bridges Redis progress pub/sub to per-connection WebSocket writers.
package ws

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/dramikei/imago/internal/redisx"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

const (
	writeTimeout = 10 * time.Second
	pingInterval = 30 * time.Second
	readDeadline = 60 * time.Second
	// terminalGracePeriod keeps the socket alive briefly after a terminal
	// event so the client can flush the final frame.
	terminalGracePeriod = 500 * time.Millisecond
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 4096,
	CheckOrigin:     func(r *http.Request) bool { return true }, // tighten for prod
}

type Hub struct {
	progress *redisx.Progress
	log      *zap.Logger
}

func NewHub(p *redisx.Progress, log *zap.Logger) *Hub {
	return &Hub{progress: p, log: log}
}

// Handle upgrades the connection and streams progress events for jobID until
// a terminal stage ("complete"/"failed") is observed or the client disconnects.
func (h *Hub) Handle(w http.ResponseWriter, r *http.Request, jobID uuid.UUID) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.log.Warn("ws upgrade failed", zap.Error(err))
		return
	}
	defer conn.Close()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	sub := h.progress.Subscribe(ctx, jobID)
	defer sub.Close()
	ch := sub.Channel()

	// pong handler resets read deadline so missed pings cause disconnect.
	conn.SetReadDeadline(time.Now().Add(readDeadline))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(readDeadline))
		return nil
	})

	// Read pump (drains client messages, mostly to detect close).
	go func() {
		defer cancel()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	ping := time.NewTicker(pingInterval)
	defer ping.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ping.C:
			_ = conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		case msg, ok := <-ch:
			if !ok {
				return
			}
			var ev redisx.ProgressEvent
			if err := json.Unmarshal([]byte(msg.Payload), &ev); err != nil {
				continue
			}
			_ = conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := conn.WriteMessage(websocket.TextMessage, []byte(msg.Payload)); err != nil {
				return
			}
			if ev.Stage == "complete" || ev.Stage == "failed" {
				time.Sleep(terminalGracePeriod)
				return
			}
		}
	}
}
