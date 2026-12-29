package ollama

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

const (
	keepAlive     = "10m"
	contextTokens = 8192
	doneByLength  = "length"
)

type (
	ChatRequest struct {
		Model        string
		ExactModel   bool
		Instructions string
		Input        string
	}

	ChatDelta struct {
		Model string
		Text  string
	}

	ChatResponse struct {
		Text         string
		Model        string
		PromptTokens int64
	}

	chatBody struct {
		Model     string        `json:"model"`
		Messages  []chatMessage `json:"messages"`
		Stream    bool          `json:"stream"`
		Think     bool          `json:"think"`
		Truncate  bool          `json:"truncate"`
		Shift     bool          `json:"shift"`
		KeepAlive string        `json:"keep_alive"`
		Options   chatOptions   `json:"options"`
	}

	chatMessage struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}

	chatOptions struct {
		ContextTokens int `json:"num_ctx"`
	}

	chatLine struct {
		Message      chatMessage `json:"message"`
		Done         bool        `json:"done"`
		DoneReason   string      `json:"done_reason"`
		PromptTokens int64       `json:"prompt_eval_count"`
		Error        string      `json:"error"`
	}
)

// newChatBody turns truncation off, because Ollama would silently drop the start of a long
// prompt, and thinking off, because it multiplies the wait for a short translation.
func newChatBody(model Model, req ChatRequest) chatBody {
	return chatBody{
		Model: model.Name,
		Messages: []chatMessage{
			{
				Role:    "system",
				Content: req.Instructions,
			},
			{
				Role:    "user",
				Content: req.Input,
			},
		},
		Stream:    true,
		KeepAlive: keepAlive,
		Options:   chatOptions{ContextTokens: contextTokens},
	}
}

func readChat(body io.Reader, model Model, onDelta func(ChatDelta)) (ChatResponse, error) {
	var text strings.Builder
	lines := json.NewDecoder(body)
	for {
		var line chatLine
		if err := lines.Decode(&line); err != nil {
			// Only the type of the error, because its text can quote the answer.
			return ChatResponse{}, fmt.Errorf("%w: %T", ErrInterrupted, err)
		}
		if line.Error != "" {
			return ChatResponse{}, ErrFailed
		}
		if line.Message.Content != "" {
			text.WriteString(line.Message.Content)
			onDelta(ChatDelta{
				Model: model.Name,
				Text:  line.Message.Content,
			})
		}
		if !line.Done {
			continue
		}
		if line.DoneReason == doneByLength {
			return ChatResponse{}, ErrIncomplete
		}
		return ChatResponse{
			Text:         text.String(),
			Model:        model.Name,
			PromptTokens: line.PromptTokens,
		}, nil
	}
}
