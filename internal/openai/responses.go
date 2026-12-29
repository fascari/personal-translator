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
	modelsTimeout   = 15 * time.Second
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
		Model        string
		ExactModel   bool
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

	var interrupted error
	return withAccess(ctx, r.session, func(ctx context.Context, token string) (Response, error) {
		if interrupted != nil {
			return Response{}, interrupted
		}
		response, err := r.ask(ctx, token, req, func(d ResponseDelta) {
			interrupted = ErrInterrupted
			onDelta(d)
		})
		if interrupted != nil && err != nil {
			interrupted = fmt.Errorf("%w: %w", ErrInterrupted, err)
		}
		return response, err
	})
}

func (r *Responses) Models(ctx context.Context) ([]Model, error) {
	ctx, cancel := context.WithTimeout(ctx, modelsTimeout)
	defer cancel()

	listed, err := withAccess(ctx, r.session, r.models.list)
	if err != nil {
		return nil, err
	}
	byDefault := inexpensive(listed)
	models := make([]Model, 0, len(listed))
	for _, m := range listed {
		models = append(models, Model{
			Slug:      m.Slug,
			Name:      m.DisplayName,
			IsDefault: m == byDefault,
		})
	}
	return models, nil
}

func (r *Responses) ask(ctx context.Context, token string, req ResponseRequest, onDelta func(ResponseDelta)) (Response, error) {
	listed, err := r.models.list(ctx, token)
	if err != nil {
		return Response{}, fmt.Errorf("asking ChatGPT: %w", err)
	}
	model, isListed := chosen(listed, req.Model)
	if !isListed && req.ExactModel {
		return Response{}, fmt.Errorf("asking for model %q: %w", req.Model, ErrModelGone)
	}
	response, err := r.generate(ctx, token, newResponseParams(model, req), responseReader{
		model:   model,
		onDelta: onDelta,
	})
	if err != nil {
		return Response{}, AskError{
			Model: model.Slug,
			Err:   err,
		}
	}
	return response, nil
}

func (r *Responses) generate(ctx context.Context, token string, params responses.ResponseNewParams, reader responseReader) (Response, error) {
	var head *http.Response
	service := responses.NewResponseService(
		option.WithAPIKey(token),
		option.WithBaseURL(r.baseURL),
		option.WithHTTPClient(r.httpClient),
		option.WithMaxRetries(0),
		option.WithResponseInto(&head),
	)
	stream := service.NewStreaming(ctx, params).WithEventsMode()
	defer func() {
		_ = stream.Close()
	}()

	for stream.Next() {
		event := stream.Current()
		if event.Type == "response.completed" {
			return reader.response(event), nil
		}
		if err := reader.accept(event, head); err != nil {
			return Response{}, err
		}
	}
	return Response{}, streamFailure(ctx, head, stream.Err())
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
