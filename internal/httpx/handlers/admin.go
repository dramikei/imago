package handlers

import (
	"net/http"

	"github.com/dramikei/imago/internal/auth"
	"github.com/dramikei/imago/internal/httpx/dto"
	"github.com/dramikei/imago/internal/httpx/middleware"
	"github.com/dramikei/imago/internal/user"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type AdminHandler struct {
	users *user.Service
}

func NewAdminHandler(u *user.Service) *AdminHandler { return &AdminHandler{users: u} }

// ListUsers godoc
// @Summary      List all users (admin only)
// @Tags         admin
// @Produce      json
// @Security     BearerAuth
// @Success      200  {array}  dto.UserResponse
// @Router       /admin/users [get]
func (h *AdminHandler) ListUsers(c *gin.Context) {
	us, err := h.users.List(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "list failed"})
		return
	}
	out := make([]dto.UserResponse, 0, len(us))
	for _, u := range us {
		out = append(out, dto.UserResponse{
			ID:        u.ID.String(),
			Email:     u.Email,
			Role:      string(u.Role),
			CreatedAt: u.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, out)
}

// ChangeRole godoc
// @Summary      Change a user's role (admin only)
// @Tags         admin
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id    path  string                  true  "user id"
// @Param        body  body  dto.ChangeRoleRequest   true  "new role"
// @Success      200   {object}  dto.UserResponse
// @Router       /admin/users/{id}/role [patch]
func (h *AdminHandler) ChangeRole(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user id"})
		return
	}
	req, ok := middleware.BindJSON[dto.ChangeRoleRequest](c)
	if !ok {
		return
	}
	role, err := auth.ParseRole(req.Role)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid role"})
		return
	}
	u, err := h.users.ChangeRole(c.Request.Context(), id, role)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, dto.UserResponse{
		ID:        u.ID.String(),
		Email:     u.Email,
		Role:      string(u.Role),
		CreatedAt: u.CreatedAt,
	})
}
