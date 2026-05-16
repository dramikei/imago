package logger

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/dramikei/imago/internal/config"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

// New builds a zap.Logger with the sinks enabled in cfg.
// dbWriter may be nil; if non-nil and cfg.Log.DB.Enabled, the DB sink is attached.
func New(cfg *config.LogConfig, dbWriter DBWriter) (*zap.Logger, error) {
	level, err := parseLevel(cfg.Level)
	if err != nil {
		return nil, err
	}
	atomicLevel := zap.NewAtomicLevelAt(level)

	var cores []zapcore.Core

	if cfg.Console.Enabled {
		encCfg := zap.NewDevelopmentEncoderConfig()
		encCfg.EncodeTime = zapcore.ISO8601TimeEncoder
		encCfg.EncodeLevel = zapcore.CapitalColorLevelEncoder
		cores = append(cores, zapcore.NewCore(
			zapcore.NewConsoleEncoder(encCfg),
			zapcore.Lock(os.Stdout),
			atomicLevel,
		))
	}

	if cfg.File.Enabled {
		if err := ensureDir(cfg.File.Path); err != nil {
			return nil, fmt.Errorf("file sink: %w", err)
		}
		rotator := &lumberjack.Logger{
			Filename:   cfg.File.Path,
			MaxSize:    cfg.File.MaxSize,
			MaxBackups: cfg.File.MaxBackups,
			MaxAge:     cfg.File.MaxAge,
			Compress:   cfg.File.Compress,
		}
		cores = append(cores, zapcore.NewCore(
			zapcore.NewJSONEncoder(prodEncoderConfig()),
			zapcore.AddSync(rotator),
			atomicLevel,
		))
	}

	if cfg.ECS.Enabled {
		if err := ensureDir(cfg.ECS.Path); err != nil {
			return nil, fmt.Errorf("ecs sink: %w", err)
		}
		f, err := os.OpenFile(cfg.ECS.Path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return nil, fmt.Errorf("open ecs file: %w", err)
		}
		cores = append(cores, zapcore.NewCore(
			NewECSEncoder(cfg.ECS.Service),
			zapcore.Lock(zapcore.AddSync(f)),
			atomicLevel,
		))
	}

	if cfg.DB.Enabled && dbWriter != nil {
		cores = append(cores, NewDBCore(dbWriter, atomicLevel, cfg.DB.BatchSize, cfg.DB.FlushInterval))
	}

	if len(cores) == 0 {
		// Fall back to stderr so we never silently swallow logs.
		cores = append(cores, zapcore.NewCore(
			zapcore.NewJSONEncoder(prodEncoderConfig()),
			zapcore.Lock(os.Stderr),
			atomicLevel,
		))
	}

	core := zapcore.NewTee(cores...)
	return zap.New(core,
		zap.AddCaller(),
		zap.AddStacktrace(zapcore.ErrorLevel),
	), nil
}

func parseLevel(s string) (zapcore.Level, error) {
	switch strings.ToLower(s) {
	case "debug":
		return zapcore.DebugLevel, nil
	case "info", "":
		return zapcore.InfoLevel, nil
	case "warn", "warning":
		return zapcore.WarnLevel, nil
	case "error":
		return zapcore.ErrorLevel, nil
	case "fatal":
		return zapcore.FatalLevel, nil
	default:
		return 0, fmt.Errorf("invalid log level %q", s)
	}
}

func prodEncoderConfig() zapcore.EncoderConfig {
	c := zap.NewProductionEncoderConfig()
	c.EncodeTime = zapcore.RFC3339NanoTimeEncoder
	c.TimeKey = "ts"
	c.MessageKey = "msg"
	c.LevelKey = "level"
	c.CallerKey = "caller"
	c.StacktraceKey = "stack"
	return c
}

func ensureDir(path string) error {
	if path == "" {
		return fmt.Errorf("empty path")
	}
	dir := path[:strings.LastIndex(path, "/")+1]
	if dir == "" {
		return nil
	}
	return os.MkdirAll(dir, 0o755)
}

// Used by DB core to keep the API simple — callers can ignore the timestamp arg.
var _ = time.Now
