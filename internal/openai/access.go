package openai

import (
	"context"
	"errors"
	"fmt"
)

// withAccess calls again once with a renewed token, because ChatGPT can reject one before it expires.
func withAccess[T any](ctx context.Context, session *Session, call func(ctx context.Context, token string) (T, error)) (T, error) {
	var none T
	access, err := session.ensureAccess(ctx)
	if err != nil {
		return none, fmt.Errorf("getting access to ChatGPT: %w", err)
	}
	result, err := callWith(ctx, access, call)
	if !errors.Is(err, errTokenRejected) {
		return result, err
	}

	renewed, renewErr := session.renewAccess(ctx, access)
	if renewErr != nil {
		return none, errors.Join(renewErr, err)
	}
	result, err = callWith(ctx, renewed, call)
	if errors.Is(err, errTokenRejected) && !errors.Is(err, ErrInterrupted) {
		return none, errors.Join(
			fmt.Errorf("%w: %w", ErrSignInRequired, err),
			session.rejectAccess(ctx, renewed),
		)
	}
	return result, err
}

func callWith[T any](ctx context.Context, access tokenAccess, call func(ctx context.Context, token string) (T, error)) (T, error) {
	ctx, release := access.bind(ctx)
	defer release()

	result, err := call(ctx, access.token)
	if err != nil && errors.Is(context.Cause(ctx), errSignedOut) {
		var none T
		return none, fmt.Errorf("using the access to ChatGPT: %w: %w", ErrSignInRequired, errSignedOut)
	}
	return result, err
}
