package desktop

import (
	"context"
	"log/slog"
)

var (
	_ slog.Handler = wailsLogHandler{}
)

type (
	// wailsLogHandler drops Debug, because Wails logs the arguments and the result
	// of every bound call at that level, so the user's text would reach the log.
	wailsLogHandler struct {
		next slog.Handler
	}
)

func newWailsLogger(logger *slog.Logger) *slog.Logger {
	return slog.New(wailsLogHandler{next: logger.Handler()})
}

func (h wailsLogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= slog.LevelInfo && h.next.Enabled(ctx, level)
}

func (h wailsLogHandler) Handle(ctx context.Context, record slog.Record) error {
	return h.next.Handle(ctx, record)
}

func (h wailsLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return wailsLogHandler{next: h.next.WithAttrs(attrs)}
}

func (h wailsLogHandler) WithGroup(name string) slog.Handler {
	return wailsLogHandler{next: h.next.WithGroup(name)}
}
