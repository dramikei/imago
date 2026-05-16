package sentryx

import (
	"fmt"
	"time"

	"github.com/dramikei/imago/internal/config"
	"github.com/getsentry/sentry-go"
	sentrygin "github.com/getsentry/sentry-go/gin"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap/zapcore"
)

// Init initializes Sentry. Returns a no-op flush func if disabled.
func Init(cfg *config.SentryConfig) (func(), error) {
	if !cfg.Enabled || cfg.DSN == "" {
		return func() {}, nil
	}
	err := sentry.Init(sentry.ClientOptions{
		Dsn:              cfg.DSN,
		Environment:      cfg.Environment,
		Release:          cfg.Release,
		TracesSampleRate: cfg.SampleRate,
		EnableTracing:    cfg.SampleRate > 0,
	})
	if err != nil {
		return nil, fmt.Errorf("sentry init: %w", err)
	}
	return func() { sentry.Flush(2 * time.Second) }, nil
}

// GinMiddleware returns a Gin middleware that reports panics and tags requests.
func GinMiddleware() gin.HandlerFunc {
	return sentrygin.New(sentrygin.Options{Repanic: true})
}

// ZapHook returns a zap.Hook function that forwards Error+ entries to Sentry.
func ZapHook() func(zapcore.Entry) error {
	return func(e zapcore.Entry) error {
		if e.Level < zapcore.ErrorLevel {
			return nil
		}
		sentry.CaptureMessage(e.Message)
		return nil
	}
}
