// Package apiapp wires the HTTP API server's fx module.
package apiapp

import (
	"github.com/dramikei/imago/internal/auth"
	"github.com/dramikei/imago/internal/config"
	"github.com/dramikei/imago/internal/conversion"
	"github.com/dramikei/imago/internal/httpx"
	"github.com/dramikei/imago/internal/httpx/handlers"
	"github.com/dramikei/imago/internal/redisx"
	"github.com/dramikei/imago/internal/storage"
	"github.com/dramikei/imago/internal/user"
	"github.com/dramikei/imago/internal/ws"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

// Module provides the HTTP server, handlers, ws hub, and gin engine.
var Module = fx.Options(
	fx.Provide(
		handlers.NewAuthHandler,
		handlers.NewAdminHandler,
		handlers.NewConversionHandler,
		newWSTicketHandler,
		handlers.NewWSHandler,
		ws.NewHub,
		newHandlersBundle,
		newGinEngine,
	),
	fx.Invoke(httpx.NewServer),
)

func newWSTicketHandler(t *redisx.TicketStore, svc *conversion.Service, cfg *config.Config) *handlers.WSTicketHandler {
	return handlers.NewWSTicketHandler(t, svc, int(cfg.JWT.WSTicketTTL.Seconds()))
}

func newHandlersBundle(
	a *handlers.AuthHandler,
	ad *handlers.AdminHandler,
	cv *handlers.ConversionHandler,
	wsT *handlers.WSTicketHandler,
	w *handlers.WSHandler,
) httpx.Handlers {
	return httpx.Handlers{Auth: a, Admin: ad, Conversion: cv, WSTicket: wsT, WS: w}
}

func newGinEngine(cfg *config.Config, log *zap.Logger, jwtMgr *auth.JWTManager, rdb *redis.Client, h httpx.Handlers) *gin.Engine {
	return httpx.NewRouter(cfg, log, jwtMgr, rdb, h, cfg.Sentry.Enabled)
}

// silence unused linter for user.Service import (used by other modules transitively).
var _ = user.NewService
var _ = storage.New
