package routing

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

var (
	errBusy    = errors.New("busy")
	errRefused = errors.New("refused")
)

func remoteCandidate() Candidate {
	return Candidate{
		Provider: "remote",
		Model:    "model-a",
		Billing:  Subscription,
	}
}

func localCandidate() Candidate {
	return Candidate{
		Provider: "local",
		Model:    "model-b",
		Billing:  Local,
	}
}

func failed(c Candidate, err error) Failure {
	return Failure{
		Candidate: c,
		Err:       err,
	}
}

func reasonOf(err error) Reason {
	switch {
	case errors.Is(err, ErrNotLocal), errors.Is(err, ErrMeteredBilling):
		return Blocked
	case errors.Is(err, errBusy):
		return Unavailable
	default:
		return Refused
	}
}

func TestChain_Walk_ShouldTryEachCandidateInOrder(t *testing.T) {
	metered := Candidate{
		Provider: "paid",
		Model:    "model-c",
		Billing:  Metered,
	}

	tests := []struct {
		name       string
		policy     Policy
		candidates []Candidate
		answers    map[string]error
		wantTried  []Candidate
		wantFailed []Failure
		wantErr    error
	}{
		{
			name:       "should stop at the first success",
			candidates: []Candidate{remoteCandidate(), localCandidate()},
			wantTried:  []Candidate{remoteCandidate()},
		},
		{
			name:       "should move on after a failure that allows it",
			candidates: []Candidate{remoteCandidate(), localCandidate()},
			answers:    map[string]error{"remote": errBusy},
			wantTried:  []Candidate{remoteCandidate(), localCandidate()},
			wantFailed: []Failure{failed(remoteCandidate(), errBusy)},
		},
		{
			name:       "should stop at a failure that does not",
			candidates: []Candidate{remoteCandidate(), localCandidate()},
			answers:    map[string]error{"remote": errRefused},
			wantTried:  []Candidate{remoteCandidate()},
			wantFailed: []Failure{failed(remoteCandidate(), errRefused)},
			wantErr:    errRefused,
		},
		{
			name:       "should report the last failure when all fail",
			candidates: []Candidate{remoteCandidate(), localCandidate()},
			answers: map[string]error{
				"remote": errBusy,
				"local":  errBusy,
			},
			wantTried:  []Candidate{remoteCandidate(), localCandidate()},
			wantFailed: []Failure{failed(remoteCandidate(), errBusy), failed(localCandidate(), errBusy)},
			wantErr:    errBusy,
		},
		{
			name:       "should never try the same candidate twice",
			candidates: []Candidate{remoteCandidate(), remoteCandidate(), localCandidate()},
			answers:    map[string]error{"remote": errBusy},
			wantTried:  []Candidate{remoteCandidate(), localCandidate()},
			wantFailed: []Failure{failed(remoteCandidate(), errBusy)},
		},
		{
			name:       "should never reach a remote provider when only local ones are allowed",
			policy:     Policy{LocalOnly: true},
			candidates: []Candidate{remoteCandidate(), localCandidate()},
			wantTried:  []Candidate{localCandidate()},
			wantFailed: []Failure{failed(remoteCandidate(), ErrNotLocal)},
		},
		{
			name:       "should never fall back to a provider that charges per use",
			candidates: []Candidate{remoteCandidate(), metered},
			answers:    map[string]error{"remote": errBusy},
			wantTried:  []Candidate{remoteCandidate()},
			wantFailed: []Failure{failed(remoteCandidate(), errBusy), failed(metered, ErrMeteredBilling)},
			wantErr:    ErrMeteredBilling,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var tried []Candidate
			chain := Chain{
				Policy:     tt.policy,
				Candidates: tt.candidates,
				ReasonOf:   reasonOf,
			}

			failures, err := chain.Walk(t.Context(), func(c Candidate) (string, error) {
				tried = append(tried, c)
				return c.Model, tt.answers[c.Provider]
			})

			require.ErrorIs(t, err, tt.wantErr)
			require.Equal(t, tt.wantTried, tried)
			require.Len(t, failures, len(tt.wantFailed))
			for i, want := range tt.wantFailed {
				require.Equal(t, want.Candidate, failures[i].Candidate)
				require.ErrorIs(t, failures[i].Err, want.Err)
			}
		})
	}
}

func TestChain_Walk_ShouldNotRepeatTheModelADefaultStoodFor(t *testing.T) {
	byDefault := remoteCandidate()
	byDefault.Model = ""
	var tried []Candidate
	chain := Chain{
		Candidates: []Candidate{byDefault, remoteCandidate(), localCandidate()},
		ReasonOf:   reasonOf,
	}

	failures, err := chain.Walk(t.Context(), func(c Candidate) (string, error) {
		tried = append(tried, c)
		if c.Provider == "remote" {
			return "model-a", errBusy
		}
		return c.Model, nil
	})

	require.NoError(t, err)
	require.Equal(t, []Candidate{byDefault, localCandidate()}, tried)
	require.Equal(t, []Failure{
		{
			Candidate: remoteCandidate(),
			Err:       errBusy,
		},
	}, failures)
}

func TestChain_Walk_ShouldStopWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var tried []Candidate
	chain := Chain{
		Candidates: []Candidate{remoteCandidate(), localCandidate()},
		ReasonOf:   reasonOf,
	}

	_, err := chain.Walk(ctx, func(c Candidate) (string, error) {
		tried = append(tried, c)
		cancel()
		return c.Model, errBusy
	})

	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, []Candidate{remoteCandidate()}, tried)
}
