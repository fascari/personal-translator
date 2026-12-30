package desktop

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestEveryDay_ShouldFollowTheClockOnTheWall(t *testing.T) {
	tests := []struct {
		name   string
		asleep time.Duration
		awake  time.Duration
		want   int32
	}{
		{
			name:  "should wait for the first day to pass",
			awake: 23*time.Hour + time.Minute,
		},
		{
			name:  "should work once for each day",
			awake: 49 * time.Hour,
			want:  2,
		},
		{
			name:   "should count the time asleep",
			asleep: 24 * time.Hour,
			awake:  61 * time.Minute,
			want:   1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				var asleep atomic.Int64
				var worked atomic.Int32
				go everyDay(ctx, func() time.Time {
					return time.Now().Add(time.Duration(asleep.Load()))
				}, func() {
					worked.Add(1)
				})
				synctest.Wait()

				asleep.Store(int64(tt.asleep))
				<-time.After(tt.awake)
				synctest.Wait()
				cancel()

				require.Equal(t, tt.want, worked.Load())
			})
		})
	}
}
