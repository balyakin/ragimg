package vision

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/balyakin/ragimg/internal/parser"
	"github.com/balyakin/ragimg/internal/retry"
)

type OllamaClient struct {
	BaseURL  string
	Model    string
	Template string
	Timeout  time.Duration
	HTTP     *http.Client
	Policy   retry.Policy
}

func NewOllama(baseURL, model, template string, timeout time.Duration) *OllamaClient {
	return &OllamaClient{
		BaseURL:  strings.TrimRight(baseURL, "/"),
		Model:    model,
		Template: template,
		Timeout:  timeout,
		HTTP:     &http.Client{},
		Policy:   retry.DefaultPolicy(),
	}
}

func (c *OllamaClient) ProviderName() string { return "ollama" }
func (c *OllamaClient) ModelName() string    { return c.Model }

func (c *OllamaClient) Describe(ctx context.Context, ref parser.ImageRef) Caption {
	cap := Caption{Ref: ref, Provider: c.ProviderName(), Model: c.Model, Detail: "auto"}
	if ref.IsRemote {
		cap.Error = fmt.Errorf("ollama provider supports local images only; remote image URLs are unsupported")
		return cap
	}
	prompt, err := RenderPrompt(c.Template, ref)
	if err != nil {
		cap.Error = err
		return cap
	}
	data, err := os.ReadFile(ref.ImagePath)
	if err != nil {
		cap.Error = err
		return cap
	}
	body, err := json.Marshal(map[string]any{
		"model":  c.Model,
		"prompt": prompt,
		"images": []string{base64.StdEncoding.EncodeToString(data)},
		"stream": false,
	})
	if err != nil {
		cap.Error = err
		return cap
	}
	var parsed ollamaResponse
	runCtx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	err = c.Policy.Do(runCtx, func() error {
		req, err := http.NewRequestWithContext(runCtx, http.MethodPost, c.BaseURL+"/api/generate", bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return &retry.HTTPStatusError{StatusCode: resp.StatusCode, Message: string(respBody)}
		}
		return json.Unmarshal(respBody, &parsed)
	})
	if err != nil {
		cap.Error = err
		return cap
	}
	cap.Text = strings.TrimSpace(parsed.Response)
	cap.Tokens = parsed.PromptEvalCount + parsed.EvalCount
	if cap.Text == "" {
		cap.Error = fmt.Errorf("ollama response was empty")
	}
	return cap
}

type ollamaResponse struct {
	Response        string `json:"response"`
	PromptEvalCount int    `json:"prompt_eval_count"`
	EvalCount       int    `json:"eval_count"`
}
