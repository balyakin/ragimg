package run

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/balyakin/ragimg/internal/config"
)

func TestStatsReadsFromProvidedStdin(t *testing.T) {
	input := `{"id":"img_1","text":"caption","metadata":{"chunk_type":"image_caption","source_file":"README.md","source_type":"markdown","image_path":"images/a.png","original_path":"images/a.png","is_remote":false,"provider":"openai","model":"gpt-5.4-mini","detail":"low","image_hash":"h","cache_key":"k","indexed_at":"2026-06-05T00:00:00Z"}}` + "\n"
	var stdout bytes.Buffer
	code, err := Stats(config.Stats{Input: "-"}, IO{
		Stdin:  strings.NewReader(input),
		Stdout: &stdout,
		Stderr: io.Discard,
	})
	if err != nil {
		t.Fatal(err)
	}
	if code != ExitSuccess {
		t.Fatalf("code = %d, want %d", code, ExitSuccess)
	}
	if !strings.Contains(stdout.String(), "Total chunks:          1") {
		t.Fatalf("stats did not use provided stdin: %s", stdout.String())
	}
}
