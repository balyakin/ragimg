package vision

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/balyakin/ragimg/internal/parser"
)

func TestOllamaDescribeStoresTokenCounts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"response":"caption","prompt_eval_count":3,"eval_count":4}`))
	}))
	defer server.Close()

	img := filepath.Join(t.TempDir(), "image.png")
	if err := os.WriteFile(img, []byte("not validated by ollama client"), 0o644); err != nil {
		t.Fatal(err)
	}
	client := NewOllama(server.URL, "llava", DefaultPromptTemplate, time.Second)
	caption := client.Describe(context.Background(), parser.ImageRef{ImagePath: img})
	if caption.Error != nil {
		t.Fatal(caption.Error)
	}
	if caption.Tokens != 7 {
		t.Fatalf("expected token count 7, got %d", caption.Tokens)
	}
}
