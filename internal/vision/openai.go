package vision

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/balyakin/ragimg/internal/parser"
	"github.com/balyakin/ragimg/internal/retry"
)

type OpenAIClient struct {
	APIKey   string
	Model    string
	Detail   string
	Template string
	Timeout  time.Duration
	HTTP     *http.Client
	Policy   retry.Policy
}

func NewOpenAI(apiKey, model, detail, template string, timeout time.Duration) *OpenAIClient {
	return &OpenAIClient{
		APIKey:   apiKey,
		Model:    model,
		Detail:   detail,
		Template: template,
		Timeout:  timeout,
		HTTP:     &http.Client{},
		Policy:   retry.DefaultPolicy(),
	}
}

func (c *OpenAIClient) ProviderName() string { return "openai" }
func (c *OpenAIClient) ModelName() string    { return c.Model }

func (c *OpenAIClient) Describe(ctx context.Context, ref parser.ImageRef) Caption {
	cap := Caption{Ref: ref, Provider: c.ProviderName(), Model: c.Model, Detail: c.Detail}
	if c.APIKey == "" {
		cap.Error = fmt.Errorf("API key required for openai provider. Set OPENAI_API_KEY, pass --api-key, use --dry-run, or run with --provider ollama")
		return cap
	}
	prompt, err := RenderPrompt(c.Template, ref)
	if err != nil {
		cap.Error = err
		return cap
	}
	imageURL, err := openAIImageURL(ref)
	if err != nil {
		cap.Error = err
		return cap
	}
	reqBody := map[string]any{
		"model": c.Model,
		"input": []any{
			map[string]any{
				"role": "user",
				"content": []any{
					map[string]any{"type": "input_text", "text": prompt},
					map[string]any{"type": "input_image", "image_url": imageURL, "detail": c.Detail},
				},
			},
		},
		"max_output_tokens": 500,
		"store":             false,
	}
	data, err := json.Marshal(reqBody)
	if err != nil {
		cap.Error = err
		return cap
	}
	var parsed openAIResponse
	runCtx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	err = c.Policy.Do(runCtx, func() error {
		req, err := http.NewRequestWithContext(runCtx, http.MethodPost, "https://api.openai.com/v1/responses", bytes.NewReader(data))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return &retry.HTTPStatusError{StatusCode: resp.StatusCode, Message: openAIErrorMessage(body, resp.Status)}
		}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return err
		}
		if parsed.Error != nil && parsed.Error.Message != "" {
			return errors.New(parsed.Error.Message)
		}
		return nil
	})
	if err != nil {
		cap.Error = err
		return cap
	}
	cap.Text = strings.TrimSpace(parsed.FirstOutputText())
	cap.Tokens = parsed.Usage.TotalTokens
	if cap.Text == "" {
		cap.Error = fmt.Errorf("openai response did not contain output_text")
	}
	return cap
}

func openAIImageURL(ref parser.ImageRef) (string, error) {
	if ref.IsRemote {
		return ref.ImagePath, nil
	}
	if strings.EqualFold(strings.TrimSpace(ref.ImagePath), "") {
		return "", fmt.Errorf("image path is empty")
	}
	if strings.EqualFold(filepath.Ext(ref.ImagePath), ".svg") {
		return "", fmt.Errorf("SVG input is unsupported by openai provider without rasterization")
	}
	data, err := os.ReadFile(ref.ImagePath)
	if err != nil {
		return "", err
	}
	return "data:" + MIMEType(ref.ImagePath) + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

type openAIResponse struct {
	Output []openAIOutput `json:"output"`
	Usage  openAIUsage    `json:"usage"`
	Error  *openAIError   `json:"error"`
}

type openAIOutput struct {
	Type    string          `json:"type"`
	Content []openAIContent `json:"content"`
}

type openAIContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type openAIUsage struct {
	TotalTokens int `json:"total_tokens"`
}

type openAIError struct {
	Message string `json:"message"`
}

func (r openAIResponse) FirstOutputText() string {
	for _, out := range r.Output {
		for _, c := range out.Content {
			if c.Type == "output_text" && strings.TrimSpace(c.Text) != "" {
				return c.Text
			}
		}
	}
	return ""
}

func openAIErrorMessage(body []byte, fallback string) string {
	var parsed openAIResponse
	if err := json.Unmarshal(body, &parsed); err == nil && parsed.Error != nil && parsed.Error.Message != "" {
		return parsed.Error.Message
	}
	return fallback
}
