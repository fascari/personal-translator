package desktop

import (
	"context"
	"time"
)

const (
	workInterval = 24 * time.Hour
	clockPoll    = time.Hour
)

// everyDay polls the wall clock, because a ticker of a day stops while the Mac sleeps.
func everyDay(ctx context.Context, now func() time.Time, work func()) {
	ticker := time.NewTicker(clockPoll)
	defer ticker.Stop()
	next := now().Round(0).Add(workInterval)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if current := now().Round(0); !current.Before(next) {
			next = current.Add(workInterval)
			work()
		}
	}
}
