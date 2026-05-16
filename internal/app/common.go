// Package app composes fx modules that the cmd binaries assemble.
package app

import (
	"context"
	"database/sql"
	"flag"

	"github.com/dramikei/imago/internal/auth"
	"github.com/dramikei/imago/internal/config"
	"github.com/dramikei/imago/internal/conversion"
	"github.com/dramikei/imago/internal/ent"
	"github.com/dramikei/imago/internal/entdb"
	"github.com/dramikei/imago/internal/logger"
	"github.com/dramikei/imago/internal/mongox"
	"github.com/dramikei/imago/internal/redisx"
	"github.com/dramikei/imago/internal/sentryx"
	"github.com/dramikei/imago/internal/storage"
	"github.com/dramikei/imago/internal/temporal"
	"github.com/dramikei/imago/internal/user"
	"github.com/redis/go-redis/v9"
	tclient "go.temporal.io/sdk/client"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
	"go.uber.org/zap"
)

// ConfigPath is the path passed via --config; set in main before fx.New.
var ConfigPath string

func init() {
	flag.StringVar(&ConfigPath, "config", "/etc/imago/config.yaml", "path to imago config yaml")
}

// Common provides the shared infrastructure for both api and worker binaries.
var Common = fx.Options(
	fx.Provide(
		provideConfig,
		provideLogger,
		provideRedis,
		provideEnt,
		provideMongo,
		provideMongoDB,
		provideMetadataRepo,
		provideS3,
		provideTemporalClient,
		provideJWT,
		provideRefreshStore,
		provideQuota,
		provideConcurrency,
		provideProgress,
		provideTicketStore,
		provideUserService,
		provideConversionService,
		provideSentryFlusher,
	),
	fx.WithLogger(func(log *zap.Logger) fxevent.Logger { return &fxevent.ZapLogger{Logger: log} }),
)

func provideConfig() (*config.Config, error) {
	if !flag.Parsed() {
		flag.Parse()
	}
	return config.Load(ConfigPath)
}

// auditWriterParams lets logger optionally use the DB writer without forcing
// ent creation order ahead of logger.
type LoggerOut struct {
	fx.Out
	Logger *zap.Logger
}

func provideLogger(lc fx.Lifecycle, cfg *config.Config) (*zap.Logger, error) {
	// First boot the logger without DB sink. The DB sink is wired post-hoc by
	// AttachDBSink (called after Ent is up) — done implicitly by passing a
	// closure-bound writer here would create a cycle.
	log, err := logger.New(&cfg.Log, nil)
	if err != nil {
		return nil, err
	}
	lc.Append(fx.Hook{OnStop: func(_ context.Context) error { return log.Sync() }})
	return log, nil
}

func provideRedis(lc fx.Lifecycle, cfg *config.Config) (*redis.Client, error) {
	rdb, err := redisx.NewClient(&cfg.Redis)
	if err != nil {
		return nil, err
	}
	lc.Append(fx.Hook{OnStop: func(_ context.Context) error { return rdb.Close() }})
	return rdb, nil
}

func provideEnt(lc fx.Lifecycle, cfg *config.Config) (*ent.Client, *sql.DB, error) {
	c, db, err := entdb.NewClient(&cfg.Postgres)
	if err != nil {
		return nil, nil, err
	}
	lc.Append(fx.Hook{OnStop: func(_ context.Context) error {
		_ = c.Close()
		return db.Close()
	}})
	return c, db, nil
}

func provideMongo(lc fx.Lifecycle, cfg *config.Config) (*mongo.Client, error) {
	cli, err := mongox.NewClient(&cfg.Mongo)
	if err != nil {
		return nil, err
	}
	lc.Append(fx.Hook{OnStop: func(ctx context.Context) error { return cli.Disconnect(ctx) }})
	return cli, nil
}

func provideMongoDB(cli *mongo.Client, cfg *config.Config) *mongo.Database {
	return mongox.Database(cli, &cfg.Mongo)
}

func provideMetadataRepo(db *mongo.Database) *mongox.MetadataRepo {
	return mongox.NewMetadataRepo(db)
}

func provideS3(cfg *config.Config) (*storage.Client, error) {
	return storage.New(&cfg.S3)
}

func provideTemporalClient(lc fx.Lifecycle, cfg *config.Config) (tclient.Client, error) {
	c, err := temporal.NewClient(&cfg.Temporal)
	if err != nil {
		return nil, err
	}
	lc.Append(fx.Hook{OnStop: func(_ context.Context) error { c.Close(); return nil }})
	return c, nil
}

func provideJWT(cfg *config.Config) *auth.JWTManager { return auth.NewJWTManager(&cfg.JWT) }
func provideRefreshStore(rdb *redis.Client, cfg *config.Config) *auth.RefreshStore {
	return auth.NewRefreshStore(rdb, &cfg.JWT)
}
func provideQuota(rdb *redis.Client) *redisx.Quota { return redisx.NewQuota(rdb) }
func provideConcurrency(rdb *redis.Client) *redisx.Concurrency {
	return redisx.NewConcurrency(rdb)
}
func provideProgress(rdb *redis.Client) *redisx.Progress { return redisx.NewProgress(rdb) }
func provideTicketStore(rdb *redis.Client, cfg *config.Config) *redisx.TicketStore {
	return redisx.NewTicketStore(rdb, cfg.JWT.WSTicketTTL)
}
func provideUserService(c *ent.Client) *user.Service { return user.NewService(c) }
func provideConversionService(cfg *config.Config, c *ent.Client, s3 *storage.Client, tcli tclient.Client, q *redisx.Quota, cc *redisx.Concurrency) *conversion.Service {
	return conversion.NewService(cfg, c, s3, tcli, q, cc)
}

// SentryFlush is the dispose function returned by sentryx.Init.
type SentryFlush func()

func provideSentryFlusher(lc fx.Lifecycle, cfg *config.Config) (SentryFlush, error) {
	flush, err := sentryx.Init(&cfg.Sentry)
	if err != nil {
		return nil, err
	}
	lc.Append(fx.Hook{OnStop: func(_ context.Context) error { flush(); return nil }})
	return flush, nil
}

