package routing

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReason_AllowsFallback_ShouldStopAtWhatAnotherProviderCannotFix(t *testing.T) {
	tests := []struct {
		name   string
		reason Reason
		want   bool
	}{
		{
			name:   "should move on after a usage or rate limit",
			reason: LimitReached,
			want:   true,
		},
		{
			name:   "should move on when the provider is unavailable",
			reason: Unavailable,
			want:   true,
		},
		{
			name:   "should move on when the connection fails",
			reason: ConnectionFailed,
			want:   true,
		},
		{
			name:   "should move on when the model is unavailable",
			reason: ModelUnavailable,
			want:   true,
		},
		{
			name:   "should move on after a timeout",
			reason: TimedOut,
			want:   true,
		},
		{
			name:   "should move past a provider the policy blocks",
			reason: Blocked,
			want:   true,
		},
		{
			name:   "should stop when an account needs the user",
			reason: AccountRejected,
		},
		{
			name:   "should stop at an invalid request",
			reason: InvalidRequest,
		},
		{
			name:   "should stop when the model refuses",
			reason: Refused,
		},
		{
			name: "should stop at a reason it does not know",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, tt.reason.AllowsFallback())
		})
	}
}
