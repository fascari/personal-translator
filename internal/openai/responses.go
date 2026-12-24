package openai

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	sdk "github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/responses"
)

const (
	responseTimeout = 2 * time.Minute
)

type (
	ResponsesOptions struct {
		Session *Session

		BaseURL    string
		HTTPClient *http.Client
	}

	Responses struct {
		session    *Session
		models     modelCatalog
		baseURL    string
		httpClient *http.Client
		timeout    time.Duration
	}

	ResponseRequest struct {
		Instructions string
		Input        string
	}

	ResponseDelta struct {
		Model string
		Text  string
	}

	Response struct {
		Text        string
		Model       string
		InputTokens int64
	}

	responseReader struct {
		model   listedModel
		onDelta func(ResponseDelta)
		text    strings.Builder
	}
)

func NewResponses(opts ResponsesOptions) *Responses {
	var client http.Client
	if opts.HTTPClient != nil {
		client = *opts.HTTPClient
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	baseURL := cmp.Or(opts.BaseURL, resource)
	return &Responses{
		session: opts.Session,
		models: modelCatalog{
			baseURL:    baseURL,
			httpClient: &client,
		},
		baseURL:    baseURL,
		httpClient: &client,
		timeout:    responseTimeout,
	}
}

func (r *Responses) Stream(ctx context.Context, req ResponseRequest, onDelta func(ResponseDelta)) (Response, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	access, err := r.session.ensureAccess(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("asking ChatGPT: %w", err)
	}
	started := false
	forward := func(d ResponseDelta) {
		started = true
		onDelta(d)
	}
	response, err := r.askWith(ctx, access, req, forward)
	if !errors.Is(err, errTokenRejected) {
		return response, err
	}

	renewed, renewErr := r.session.renewAccess(ctx, access)
	if renewErr != nil {
		return Response{}, errors.Join(renewErr, err)
	}
	if started {
		return Response{}, fmt.Errorf("%w: %w", ErrInterrupted, err)
	}
	response, err = r.askWith(ctx, renewed, req, forward)
	if errors.Is(err, errTokenRejected) {
		return Response{}, errors.Join(
			fmt.Errorf("%w: %w", ErrSignInRequired, err),
			r.session.rejectAccess(ctx, renewed),
		)
	}
	return response, err
}

func (r *Responses) askWith(ctx context.Context, access tokenAccess, req ResponseRequest, onDelta func(ResponseDelta)) (Response, error) {
	ctx, release := access.bind(ctx)
	defer release()

	response, err := r.ask(ctx, access.token, req, onDelta)
	if err != nil && errors.Is(context.Cause(ctx), errSignedOut) {
		return Response{}, fmt.Errorf("asking ChatGPT: %w: %w", ErrSignInRequired, errSignedOut)
	}
	return response, err
}

func (r *Responses) ask(ctx context.Context, token string, req ResponseRequest, onDelta func(ResponseDelta)) (Response, error) {
	model, err := r.models.defaultModel(ctx, token)
	if err != nil {
		return Response{}, fmt.Errorf("asking ChatGPT: %w", err)
	}

	var head *http.Response
	service := responses.NewResponseService(
		option.WithAPIKey(token),
		option.WithBaseURL(r.baseURL),
		option.WithHTTPClient(r.httpClient),
		option.WithMaxRetries(0),
		option.WithResponseInto(&head),
	)
	stream := service.NewStreaming(ctx, newResponseParams(model, req)).WithEventsMode()
	defer func() {
		_ = stream.Close()
	}()

	reader := responseReader{
		model:   model,
		onDelta: onDelta,
	}
	for stream.Next() {
		event := stream.Current()
		if event.Type == "response.completed" {
			return reader.response(event), nil
		}
		if err := reader.accept(event, head); err != nil {
			return Response{}, fmt.Errorf("asking %s: %w", model.Slug, err)
		}
	}
	return Response{}, fmt.Errorf("asking %s: %w", model.Slug, streamFailure(ctx, head, stream.Err()))
}

func newResponseParams(model listedModel, req ResponseRequest) responses.ResponseNewParams {
	return responses.ResponseNewParams{
		Model:        model.Slug,
		Instructions: sdk.String(req.Instructions),
		Input: responses.ResponseNewParamsInputUnion{
			OfInputItemList: responses.ResponseInputParam{
				responses.ResponseInputItemParamOfMessage(req.Input, responses.EasyInputMessageRoleUser),
			},
		},
		Store: sdk.Bool(false),
	}
}

func (r *responseReader) accept(event responses.ResponseStreamEventUnion, head *http.Response) error {
	failure := newResponseError(head)
	switch event.Type {
	case "response.output_text.delta":
		r.text.WriteString(event.Delta)
		r.onDelta(ResponseDelta{
			Model: r.model.DisplayName,
			Text:  event.Delta,
		})
		return nil
	case "response.refusal.done":
		return fmt.Errorf("%w: %w", ErrRefused, failure)
	case "response.incomplete":
		return fmt.Errorf("%w: %q: %w", ErrIncomplete, event.Response.IncompleteDetails.Reason, failure)
	case "response.failed":
		failure.Code = string(event.Response.Error.Code)
		return fmt.Errorf("%w: %w", failure.class(), failure)
	case "error":
		failure.Code = errorCode([]byte(event.RawJSON()))
		return fmt.Errorf("%w: %w", failure.class(), failure)
	default:
		return nil
	}
}

func (r *responseReader) response(completed responses.ResponseStreamEventUnion) Response {
	return Response{
		Text:        r.text.String(),
		Model:       r.model.DisplayName,
		InputTokens: completed.Response.Usage.InputTokens,
	}
}

// streamFailure gives only the type of an error raised after the response
// began, because a decoding error can quote the text of the response.
func streamFailure(ctx context.Context, head *http.Response, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if head == nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	failure := newResponseError(head)
	if rejected, ok := errors.AsType[*sdk.Error](err); ok {
		failure.Code = rejected.Code
		return fmt.Errorf("%w: %w", failure.class(), failure)
	}
	if head.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %w", failure.class(), failure)
	}
	return fmt.Errorf("%w: %T: %w", ErrInterrupted, err, failure)
}
