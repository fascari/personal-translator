package routing

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPolicy_Check_ShouldNeverAllowAnUnexpectedCharge(t *testing.T) {
	tests := []struct {
		name    string
		policy  Policy
		class   BillingClass
		wantErr error
	}{
		{
			name:  "should allow a subscription",
			class: "subscription",
		},
		{
			name:  "should allow a free provider",
			class: "free",
		},
		{
			name:  "should allow a local provider",
			class: "local",
		},
		{
			name:    "should refuse a metered provider by default",
			class:   "metered",
			wantErr: ErrMeteredBilling,
		},
		{
			name:   "should allow a metered provider the user opted into",
			policy: Policy{AllowMetered: true},
			class:  "metered",
		},
		{
			name:    "should refuse an unknown class even after the opt-in",
			policy:  Policy{AllowMetered: true},
			class:   "unknown",
			wantErr: ErrUnknownBilling,
		},
		{
			name:    "should refuse a missing class",
			class:   "",
			wantErr: ErrUnknownBilling,
		},
		{
			name:   "should allow a local provider when only those are allowed",
			policy: Policy{LocalOnly: true},
			class:  "local",
		},
		{
			name:    "should refuse a subscription when only local providers are allowed",
			policy:  Policy{LocalOnly: true},
			class:   "subscription",
			wantErr: ErrNotLocal,
		},
		{
			name: "should refuse an allowed metered provider when only local ones are allowed",
			policy: Policy{
				AllowMetered: true,
				LocalOnly:    true,
			},
			class:   "metered",
			wantErr: ErrNotLocal,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.ErrorIs(t, tt.policy.Check(tt.class), tt.wantErr)
		})
	}
}
