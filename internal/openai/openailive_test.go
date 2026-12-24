//go:build integration

package openai

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAuth_SignIn_ShouldConnectToTheRealChatGPT(t *testing.T) {
	if os.Getenv("PT_LIVE_SIGNIN") != "1" {
		t.Skip("set PT_LIVE_SIGNIN=1 to sign in against the real ChatGPT")
	}

	secrets := &memorySecrets{}
	auth := New(Options{
		Session: NewSession(SessionOptions{Accounts: NewAccounts(&memoryRecords{}, secrets)}),
		HostIDs: fixedHostID{},
		OpenBrowser: func(entrance string) error {
			return exec.CommandContext(t.Context(), "open", entrance).Run()
		},
		AgentName:     agentName,
		SignInTimeout: 3 * time.Minute,
	})

	account, err := auth.SignIn(t.Context())

	require.NoError(t, err)
	require.NotEmpty(t, account.Email)
	t.Logf("signed in: plan usage enabled=%t, welcome pending=%t", account.PlanUsageEnabled, account.WelcomePending)
	require.Len(t, secrets.all(), 1)
}
