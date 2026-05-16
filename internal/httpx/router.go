package httpx

import (
	"net/http"
	"time"

	_ "github.com/dramikei/imago/api/docs" // swag-generated docs
	"github.com/dramikei/imago/internal/auth"
	"github.com/dramikei/imago/internal/config"
	"github.com/dramikei/imago/internal/httpx/handlers"
	mw "github.com/dramikei/imago/internal/httpx/middleware"
	"github.com/dramikei/imago/internal/sentryx"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	swaggerfiles "github.com/swaggo/files"
	ginswagger "github.com/swaggo/gin-swagger"
	"go.uber.org/zap"
)

type Handlers struct {
	Auth       *handlers.AuthHandler
	Admin      *handlers.AdminHandler
	Conversion *handlers.ConversionHandler
	WSTicket   *handlers.WSTicketHandler
	WS         *handlers.WSHandler
}

func NewRouter(cfg *config.Config, log *zap.Logger, jwtMgr *auth.JWTManager, rdb *redis.Client, h Handlers, sentryEnabled bool) *gin.Engine {
	gin.SetMode(cfg.Server.Mode)
	r := gin.New()

	r.Use(mw.RequestID())
	r.Use(mw.AccessLog(log))
	r.Use(mw.Recovery(log))
	if sentryEnabled {
		r.Use(sentryx.GinMiddleware())
	}

	// Cap upload size globally; per-handler can still raise it.
	r.MaxMultipartMemory = cfg.Server.MaxUploadBytes

	v1 := r.Group("/api/v1")

	v1.GET("/health", handlers.Health)
	v1.GET("/docs/*any", ginswagger.WrapHandler(swaggerfiles.Handler))

	// Auth (public)
	authGroup := v1.Group("/auth")
	authLimit := mw.PerIPRateLimit(rdb, "auth", 20, time.Minute)
	authGroup.POST("/signup", authLimit, h.Auth.Signup)
	authGroup.POST("/signin", authLimit, h.Auth.Signin)
	authGroup.POST("/refresh", authLimit, h.Auth.Refresh)

	// Authenticated
	authed := v1.Group("")
	authed.Use(mw.Auth(jwtMgr))
	authed.POST("/auth/logout", h.Auth.Logout)
	authed.GET("/me", h.Auth.Me)

	authed.POST("/convert", multipartSizeLimit(cfg.Server.MaxUploadBytes), h.Conversion.Convert)
	authed.GET("/jobs", h.Conversion.ListJobs)
	authed.GET("/jobs/:id", h.Conversion.GetJob)
	authed.GET("/jobs/:id/download", h.Conversion.Download)

	authed.POST("/ws/ticket", h.WSTicket.IssueTicket)

	// Admin
	admin := authed.Group("/admin")
	admin.Use(mw.RequireRole(auth.RoleAdmin))
	admin.GET("/users", h.Admin.ListUsers)
	admin.PATCH("/users/:id/role", h.Admin.ChangeRole)

	// WebSocket — auth via ticket, not JWT (so it can live outside the authed group).
	v1.GET("/ws/connect", h.WS.Connect)

	return r
}

func multipartSizeLimit(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		c.Next()
	}
}
