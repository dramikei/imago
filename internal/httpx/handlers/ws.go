package handlers

import (
	"net/http"

	"github.com/dramikei/imago/internal/redisx"
	"github.com/dramikei/imago/internal/ws"
	"github.com/gin-gonic/gin"
)

type WSHandler struct {
	tickets *redisx.TicketStore
	hub     *ws.Hub
}

func NewWSHandler(t *redisx.TicketStore, h *ws.Hub) *WSHandler {
	return &WSHandler{tickets: t, hub: h}
}

// Connect godoc
// @Summary      Upgrade to WebSocket for live job progress
// @Description  Exchange a ticket (from POST /ws/ticket) and receive JSON progress frames until the job completes.
// @Tags         websocket
// @Param        ticket  query  string  true  "single-use ticket"
// @Router       /ws/connect [get]
func (h *WSHandler) Connect(c *gin.Context) {
	tok := c.Query("ticket")
	if tok == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing ticket"})
		return
	}
	t, err := h.tickets.Consume(c.Request.Context(), tok)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired ticket"})
		return
	}
	h.hub.Handle(c.Writer, c.Request, t.JobID)
}
