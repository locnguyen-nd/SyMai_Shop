// Package logger tạo slog JSON logger (journald-friendly).
package logger

import (
	"io"
	"log/slog"
)

// New trả logger JSON ghi ra w.
func New(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level}))
}
