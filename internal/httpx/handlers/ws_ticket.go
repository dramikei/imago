package handlers

import (
	"net/http"

	"github.com/dramikei/imago/internal/auth"
	"github.com/dramikei/imago/internal/conversion"
	"github.com/dramikei/imago/internal/httpx/dto"
	"github.com/dramikei/imago/internal/httpx/middleware"
	"github.com/dramikei/imago/internal/redisx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type WSTicketHandler struct {
	tickets *redisx.TicketStore
	svc     *conversion.Service
	ttlSec  int
}

func NewWSTicketHandler(t *redisx.TicketStore, svc *conversion.Service, ttlSec int) *WSTicketHandler {
	return &WSTicketHandler{tickets: t, svc: svc, ttlSec: ttlSec}
}

// IssueTicket godoc
// @Summary      Issue a single-use WebSocket ticket for a job
// @Description  Bound to the caller and the job id; expires in 30 seconds. Use the returned ticket on /ws/connect.
// @Tags         websocket
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body  body  dto.WSTicketRequest  true  "job id"
// @Success      200  {object}  dto.WSTicketResponse
// @Router       /ws/ticket [post]
func (h *WSTicketHandler) IssueTicket(c *gin.Context) {
	cl := middleware.ClaimsFrom(c)
	req, ok := middleware.BindJSON[dto.WSTicketRequest](c)
	if !ok {
		return
	}
	jobID, err := uuid.Parse(req.JobID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid job id"})
		return
	}
	job, err := h.svc.GetJob(c.Request.Context(), jobID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
		return
	}
	if cl.Role != auth.RoleAdmin && job.UserID != cl.UserID {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	tok, err := h.tickets.Issue(c.Request.Context(), cl.UserID, jobID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "issue ticket"})
		return
	}
	c.JSON(http.StatusOK, dto.WSTicketResponse{Ticket: tok, ExpiresIn: h.ttlSec})
}
