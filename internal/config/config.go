package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	Server   ServerConfig   `mapstructure:"server"`
	Postgres PostgresConfig `mapstructure:"postgres"`
	Mongo    MongoConfig    `mapstructure:"mongo"`
	Redis    RedisConfig    `mapstructure:"redis"`
	S3       S3Config       `mapstructure:"s3"`
	Temporal TemporalConfig `mapstructure:"temporal"`
	JWT      JWTConfig      `mapstructure:"jwt"`
	Log      LogConfig      `mapstructure:"log"`
	Sentry   SentryConfig   `mapstructure:"sentry"`
	Quota    QuotaConfig    `mapstructure:"quota"`
	Seed     SeedConfig     `mapstructure:"seed"`
}

type ServerConfig struct {
	Host            string        `mapstructure:"host"`
	Port            int           `mapstructure:"port"`
	ReadTimeout     time.Duration `mapstructure:"read_timeout"`
	WriteTimeout    time.Duration `mapstructure:"write_timeout"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout"`
	MaxUploadBytes  int64         `mapstructure:"max_upload_bytes"`
	Mode            string        `mapstructure:"mode"` // debug | release | test
}

type PostgresConfig struct {
	DSN             string        `mapstructure:"dsn"`
	MaxOpenConns    int           `mapstructure:"max_open_conns"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns"`
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime"`
}

type MongoConfig struct {
	URI      string `mapstructure:"uri"`
	Database string `mapstructure:"database"`
}

type RedisConfig struct {
	Addr     string `mapstructure:"addr"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
}

type S3Config struct {
	Endpoint        string `mapstructure:"endpoint"`
	Region          string `mapstructure:"region"`
	AccessKey       string `mapstructure:"access_key"`
	SecretKey       string `mapstructure:"secret_key"`
	UseSSL          bool   `mapstructure:"use_ssl"`
	BucketOriginals string `mapstructure:"bucket_originals"`
	BucketConverted string `mapstructure:"bucket_converted"`
}

type TemporalConfig struct {
	HostPort  string `mapstructure:"host_port"`
	Namespace string `mapstructure:"namespace"`
	TaskQueue string `mapstructure:"task_queue"`
}

type JWTConfig struct {
	Secret              string        `mapstructure:"secret"`
	Issuer              string        `mapstructure:"issuer"`
	AccessTokenTTL      time.Duration `mapstructure:"access_token_ttl"`
	RefreshTokenTTL     time.Duration `mapstructure:"refresh_token_ttl"`
	WSTicketTTL         time.Duration `mapstructure:"ws_ticket_ttl"`
}

type LogConfig struct {
	Level   string         `mapstructure:"level"`
	Console ConsoleSink    `mapstructure:"console"`
	File    FileSink       `mapstructure:"file"`
	DB      DBSink         `mapstructure:"db"`
	ECS     ECSSink        `mapstructure:"ecs"`
}

type ConsoleSink struct {
	Enabled bool `mapstructure:"enabled"`
}

type FileSink struct {
	Enabled    bool   `mapstructure:"enabled"`
	Path       string `mapstructure:"path"`
	MaxSize    int    `mapstructure:"max_size"` // MB
	MaxBackups int    `mapstructure:"max_backups"`
	MaxAge     int    `mapstructure:"max_age"` // days
	Compress   bool   `mapstructure:"compress"`
}

type DBSink struct {
	Enabled       bool          `mapstructure:"enabled"`
	BatchSize     int           `mapstructure:"batch_size"`
	FlushInterval time.Duration `mapstructure:"flush_interval"`
}

type ECSSink struct {
	Enabled bool   `mapstructure:"enabled"`
	Path    string `mapstructure:"path"`
	Service string `mapstructure:"service"`
}

type SentryConfig struct {
	Enabled     bool    `mapstructure:"enabled"`
	DSN         string  `mapstructure:"dsn"`
	Environment string  `mapstructure:"environment"`
	Release     string  `mapstructure:"release"`
	SampleRate  float64 `mapstructure:"sample_rate"`
}

type RoleQuota struct {
	DailyLimit    int `mapstructure:"daily_limit"`     // -1 = unlimited
	ParallelLimit int `mapstructure:"parallel_limit"`  // -1 = unlimited
}

type QuotaConfig struct {
	Free  RoleQuota `mapstructure:"free"`
	Paid  RoleQuota `mapstructure:"paid"`
	Admin RoleQuota `mapstructure:"admin"`
}

type SeedConfig struct {
	AdminEmail    string `mapstructure:"admin_email"`
	AdminPassword string `mapstructure:"admin_password"`
}

// Load reads configuration from configPath (yaml) overlaid with IMAGO_* env vars.
func Load(configPath string) (*Config, error) {
	v := viper.New()
	v.SetEnvPrefix("IMAGO")
	v.AutomaticEnv()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	setDefaults(v)

	if configPath != "" {
		v.SetConfigFile(configPath)
		if err := v.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("read config %q: %w", configPath, err)
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("server.host", "0.0.0.0")
	v.SetDefault("server.port", 8080)
	v.SetDefault("server.read_timeout", "30s")
	v.SetDefault("server.write_timeout", "60s")
	v.SetDefault("server.shutdown_timeout", "15s")
	v.SetDefault("server.max_upload_bytes", 25<<20) // 25 MiB
	v.SetDefault("server.mode", "release")

	v.SetDefault("postgres.max_open_conns", 25)
	v.SetDefault("postgres.max_idle_conns", 5)
	v.SetDefault("postgres.conn_max_lifetime", "30m")

	v.SetDefault("mongo.database", "imago")

	v.SetDefault("redis.db", 0)

	v.SetDefault("s3.bucket_originals", "imago-originals")
	v.SetDefault("s3.bucket_converted", "imago-converted")
	v.SetDefault("s3.use_ssl", false)
	v.SetDefault("s3.region", "us-east-1")

	v.SetDefault("temporal.namespace", "default")
	v.SetDefault("temporal.task_queue", "imago-conversion")

	v.SetDefault("jwt.issuer", "imago")
	v.SetDefault("jwt.access_token_ttl", "15m")
	v.SetDefault("jwt.refresh_token_ttl", "168h") // 7d
	v.SetDefault("jwt.ws_ticket_ttl", "30s")

	v.SetDefault("log.level", "info")
	v.SetDefault("log.console.enabled", true)
	v.SetDefault("log.file.enabled", false)
	v.SetDefault("log.file.path", "/var/log/imago/imago.log")
	v.SetDefault("log.file.max_size", 100)
	v.SetDefault("log.file.max_backups", 5)
	v.SetDefault("log.file.max_age", 14)
	v.SetDefault("log.file.compress", true)
	v.SetDefault("log.db.enabled", false)
	v.SetDefault("log.db.batch_size", 100)
	v.SetDefault("log.db.flush_interval", "2s")
	v.SetDefault("log.ecs.enabled", false)
	v.SetDefault("log.ecs.path", "/var/log/imago/imago.ecs.log")
	v.SetDefault("log.ecs.service", "imago")

	v.SetDefault("sentry.enabled", false)
	v.SetDefault("sentry.environment", "development")
	v.SetDefault("sentry.sample_rate", 1.0)

	v.SetDefault("quota.free.daily_limit", 10)
	v.SetDefault("quota.free.parallel_limit", 1)
	v.SetDefault("quota.paid.daily_limit", 100)
	v.SetDefault("quota.paid.parallel_limit", 10)
	v.SetDefault("quota.admin.daily_limit", -1)
	v.SetDefault("quota.admin.parallel_limit", -1)
}

func (c *Config) validate() error {
	if c.JWT.Secret == "" {
		return fmt.Errorf("jwt.secret is required (set IMAGO_JWT_SECRET)")
	}
	if c.Postgres.DSN == "" {
		return fmt.Errorf("postgres.dsn is required (set IMAGO_POSTGRES_DSN)")
	}
	if c.Mongo.URI == "" {
		return fmt.Errorf("mongo.uri is required (set IMAGO_MONGO_URI)")
	}
	if c.Redis.Addr == "" {
		return fmt.Errorf("redis.addr is required (set IMAGO_REDIS_ADDR)")
	}
	if c.S3.Endpoint == "" {
		return fmt.Errorf("s3.endpoint is required (set IMAGO_S3_ENDPOINT)")
	}
	if c.Temporal.HostPort == "" {
		return fmt.Errorf("temporal.host_port is required (set IMAGO_TEMPORAL_HOST_PORT)")
	}
	return nil
}
