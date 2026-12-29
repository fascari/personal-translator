package routing

import (
	"cmp"
	"context"
	"slices"
)

type (
	Candidate struct {
		Provider string
		Model    string
		Billing  BillingClass
	}

	Failure struct {
		Candidate Candidate
		Err       error
	}

	Chain struct {
		Policy     Policy
		Candidates []Candidate
		ReasonOf   func(error) Reason
	}
)

// Walk takes from try the model it really asked, because an empty one stands for a default
// that can also be listed by name.
func (c Chain) Walk(ctx context.Context, try func(Candidate) (model string, err error)) ([]Failure, error) {
	var (
		failures []Failure
		last     error
	)
	for _, candidate := range c.Candidates {
		if ctx.Err() != nil {
			return failures, ctx.Err()
		}
		if hasFailed(failures, candidate) {
			continue
		}
		last = c.Policy.Check(candidate.Billing)
		if last == nil {
			var model string
			model, last = try(candidate)
			candidate.Model = cmp.Or(model, candidate.Model)
		}
		if last == nil {
			return failures, nil
		}
		failures = append(failures, Failure{
			Candidate: candidate,
			Err:       last,
		})
		if !c.ReasonOf(last).AllowsFallback() {
			break
		}
	}
	if ctx.Err() != nil {
		return failures, ctx.Err()
	}
	return failures, last
}

func hasFailed(failures []Failure, candidate Candidate) bool {
	return slices.ContainsFunc(failures, func(f Failure) bool {
		return f.Candidate == candidate
	})
}
