package run

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/balyakin/ragimg/internal/config"
)

func TestReportReadsFromProvidedStdin(t *testing.T) {
	input := `{"id":"img_1","text":"caption from stdin","metadata":{"chunk_type":"image_caption","source_file":"README.md","source_type":"markdown","image_path":"https://example.com/a.png","original_path":"https://example.com/a.png","is_remote":true,"provider":"openai","model":"gpt-5.4-mini","detail":"low","image_hash":"h","cache_key":"k","indexed_at":"2026-06-05T00:00:00Z"}}` + "\n"
	var stdout bytes.Buffer
	code, err := Report(config.Report{Input: "-", Output: "-", MaxEmbedBytes: 2_097_152}, IO{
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
	if !bytes.Contains(stdout.Bytes(), []byte("caption from stdin")) {
		t.Fatalf("report did not use provided stdin: %s", stdout.String())
	}
}
