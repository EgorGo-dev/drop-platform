// Package logging создаёт структурированный JSON-логгер (slog).
// Все сервисы пишут в STDOUT — так требуют правила эксплуатации:
// контейнер не хранит логи у себя, их собирает платформа.
package logging

import (
	"log/slog"
	"os"
	"strings"
)

// New возвращает JSON-логгер с нужным уровнем.
func New(level string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl})
	return slog.New(handler).With("app", "drop-platform")
}
