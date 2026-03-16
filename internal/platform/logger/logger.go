package logger

import (
	"gin_gorm_oj/internal/platform/config"
	"log/slog"
	"os"
	"strings"
)

var L *slog.Logger

func init() {
	L = build(config.GetString("LOG_LEVEL", "info"))
}

func ConfigureFromEnv() {
	L = build(config.GetString("LOG_LEVEL", "info"))
}

func build(mode string) *slog.Logger {
	mode = strings.ToLower(strings.TrimSpace(mode))
	level := new(slog.LevelVar)
	switch mode {
	case "debug":
		level.Set(slog.LevelDebug)
	case "warn":
		level.Set(slog.LevelWarn)
	case "error":
		level.Set(slog.LevelError)
	default:
		level.Set(slog.LevelInfo)
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
}
