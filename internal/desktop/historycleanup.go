package desktop

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/fascari/personal-translator/internal/history"
	"github.com/fascari/personal-translator/internal/settings"
)

type (
	historyCleanupOptions struct {
		Entries     history.Store
		Preferences settings.Store
		Now         func() time.Time
		Logger      *slog.Logger
	}

	historyCleanup struct {
		entries     history.Store
		preferences settings.Store
		logger      *slog.Logger

		cancel  context.CancelFunc
		running sync.WaitGroup
	}
)

// startHistoryCleanup deletes once before it returns, because a window that opens first would list expired entries.
func startHistoryCleanup(ctx context.Context, opts historyCleanupOptions) *historyCleanup {
	ctx, cancel := context.WithCancel(ctx)
	c := &historyCleanup{
		entries:     opts.Entries,
		preferences: opts.Preferences,
		logger:      opts.Logger,
		cancel:      cancel,
	}
	c.deleteExpired(ctx)
	c.running.Go(func() {
		everyDay(ctx, opts.Now, func() {
			c.deleteExpired(ctx)
		})
	})
	return c
}

func (c *historyCleanup) deleteExpired(ctx context.Context) {
	saved, err := c.preferences.Preferences(ctx)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		c.logger.Error("read the history retention", "error", err)
		return
	}
	err = c.entries.DeleteExpired(ctx, history.Retention(saved.HistoryRetention))
	if err != nil && ctx.Err() == nil {
		c.logger.Error("delete expired history", "error", err)
	}
}

func (c *historyCleanup) close() {
	c.cancel()
	c.running.Wait()
}
