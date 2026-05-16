package handlers

import (
	"errors"
	"net/http"

	"github.com/dramikei/imago/internal/auth"
	"github.com/dramikei/imago/internal/config"
	"github.com/dramikei/imago/internal/httpx/dto"
	"github.com/dramikei/imago/internal/httpx/middleware"
	"github.com/dramikei/imago/internal/redisx"
	"github.com/dramikei/imago/internal/user"
	"github.com/gin-gonic/gin"
)

type AuthHandler struct {
	users    *user.Service
	jwt      *auth.JWTManager
	refresh  *auth.RefreshStore
	quota    *redisx.Quota
	cfg      *config.Config
}

func NewAuthHandler(users *user.Service, jwt *auth.JWTManager, refresh *auth.RefreshStore, quota *redisx.Quota, cfg *config.Config) *AuthHandler {
	return &AuthHandler{users: users, jwt: jwt, refresh: refresh, quota: quota, cfg: cfg}
}

// Signup godoc
// @Summary      Register a new user
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body  dto.SignupRequest  true  "credentials"
// @Success      201  {object}  dto.UserResponse
// @Failure      400  {object}  map[string]any
// @Failure      409  {object}  map[string]any
// @Router       /auth/signup [post]
func (h *AuthHandler) Signup(c *gin.Context) {
	req, ok := middleware.BindJSON[dto.SignupRequest](c)
	if !ok {
		return
	}
	u, err := h.users.Signup(c.Request.Context(), req.Email, req.Password)
	if errors.Is(err, user.ErrEmailTaken) {
		c.JSON(http.StatusConflict, gin.H{"error": "email already registered"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create user"})
		return
	}
	c.JSON(http.StatusCreated, dto.UserResponse{
		ID:        u.ID.String(),
		Email:     u.Email,
		Role:      string(u.Role),
		CreatedAt: u.CreatedAt,
	})
}

// Signin godoc
// @Summary      Sign in and receive tokens
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body  dto.SigninRequest  true  "credentials"
// @Success      200  {object}  dto.TokenPair
// @Failure      401  {object}  map[string]any
// @Router       /auth/signin [post]
func (h *AuthHandler) Signin(c *gin.Context) {
	req, ok := middleware.BindJSON[dto.SigninRequest](c)
	if !ok {
		return
	}
	u, err := h.users.Authenticate(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}
	role := user.EntRoleToAuth(u.Role)
	access, err := h.jwt.Issue(u.ID, u.Email, role)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "issue token"})
		return
	}
	refresh, _, err := h.refresh.Issue(c.Request.Context(), u.ID, u.Email, role, "")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "issue refresh"})
		return
	}
	c.JSON(http.StatusOK, dto.TokenPair{
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresIn:    int(h.cfg.JWT.AccessTokenTTL.Seconds()),
		TokenType:    "Bearer",
	})
}

// Refresh godoc
// @Summary      Rotate refresh token and get a new access token
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body  dto.RefreshRequest  true  "refresh token"
// @Success      200  {object}  dto.TokenPair
// @Failure      401  {object}  map[string]any
// @Router       /auth/refresh [post]
func (h *AuthHandler) Refresh(c *gin.Context) {
	req, ok := middleware.BindJSON[dto.RefreshRequest](c)
	if !ok {
		return
	}
	rec, err := h.refresh.Consume(c.Request.Context(), req.RefreshToken)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid refresh token"})
		return
	}
	access, err := h.jwt.Issue(rec.UserID, rec.Email, rec.Role)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "issue token"})
		return
	}
	newRefresh, _, err := h.refresh.Issue(c.Request.Context(), rec.UserID, rec.Email, rec.Role, rec.ChainID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "issue refresh"})
		return
	}
	c.JSON(http.StatusOK, dto.TokenPair{
		AccessToken:  access,
		RefreshToken: newRefresh,
		ExpiresIn:    int(h.cfg.JWT.AccessTokenTTL.Seconds()),
		TokenType:    "Bearer",
	})
}

// Logout godoc
// @Summary      Revoke a refresh token chain
// @Tags         auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body  body  dto.LogoutRequest  true  "refresh token to revoke"
// @Success      204  "No Content"
// @Router       /auth/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	req, ok := middleware.BindJSON[dto.LogoutRequest](c)
	if !ok {
		return
	}
	_ = h.refresh.RevokeByToken(c.Request.Context(), req.RefreshToken)
	c.Status(http.StatusNoContent)
}

// Me godoc
// @Summary      Get current user profile and quota status
// @Tags         auth
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  dto.MeResponse
// @Router       /me [get]
func (h *AuthHandler) Me(c *gin.Context) {
	cl := middleware.ClaimsFrom(c)
	u, err := h.users.Get(c.Request.Context(), cl.UserID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	used, _ := h.quota.Current(c.Request.Context(), u.ID)
	rq := quotaForRole(h.cfg, cl.Role)
	c.JSON(http.StatusOK, dto.MeResponse{
		User: dto.UserResponse{
			ID:        u.ID.String(),
			Email:     u.Email,
			Role:      string(u.Role),
			CreatedAt: u.CreatedAt,
		},
		QuotaUsed:     used,
		QuotaLimit:    rq.DailyLimit,
		ParallelLimit: rq.ParallelLimit,
	})
}

func quotaForRole(cfg *config.Config, r auth.Role) config.RoleQuota {
	switch r {
	case auth.RoleAdmin:
		return cfg.Quota.Admin
	case auth.RolePaid:
		return cfg.Quota.Paid
	default:
		return cfg.Quota.Free
	}
}
