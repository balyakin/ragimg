package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveIndexRejectsUnknownConfigKeys(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, ".ragimg.yaml")
	if err := os.WriteFile(cfgPath, []byte("docs: .\napi_key: secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	values := DefaultIndex()
	values.Config = cfgPath
	_, err := ResolveIndex(values, FlagSet{"config": true})
	if err == nil {
		t.Fatal("expected unknown key error")
	}
}

func TestResolveIndexConfigPathsRelativeToConfig(t *testing.T) {
	dir := t.TempDir()
	docs := filepath.Join(dir, "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, ".ragimg.yaml")
	if err := os.WriteFile(cfgPath, []byte("docs: docs\noutput: out/chunks.jsonl\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	values := DefaultIndex()
	values.Config = cfgPath
	cfg, err := ResolveIndex(values, FlagSet{"config": true})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Docs != docs {
		t.Fatalf("docs path not relative to config: %s", cfg.Docs)
	}
	if cfg.Output != filepath.Join(dir, "out", "chunks.jsonl") {
		t.Fatalf("output path not relative to config: %s", cfg.Output)
	}
}

func TestResolveIndexRejectsInvalidDetailBeforeOllamaOverride(t *testing.T) {
	docs := t.TempDir()
	values := DefaultIndex()
	values.Docs = docs
	values.Provider = ProviderOllama
	values.Detail = "invalid"
	_, err := ResolveIndex(values, FlagSet{"docs": true, "provider": true, "detail": true})
	if err == nil {
		t.Fatal("expected invalid detail to be rejected")
	}
}

func TestResolveIndexAppliesOpenAIKeyAfterProviderFlag(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-test")
	dir := t.TempDir()
	docs := filepath.Join(dir, "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, ".ragimg.yaml")
	if err := os.WriteFile(cfgPath, []byte("docs: docs\nprovider: ollama\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	values := DefaultIndex()
	values.Config = cfgPath
	values.Provider = ProviderOpenAI
	cfg, err := ResolveIndex(values, FlagSet{"config": true, "provider": true})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIKey != "sk-test" {
		t.Fatalf("OPENAI_API_KEY was not applied after provider flag: %q", cfg.APIKey)
	}
}

func TestResolveIndexAcceptsNonEmptyRagimgNoColor(t *testing.T) {
	t.Setenv("RAGIMG_NO_COLOR", "true")
	docs := t.TempDir()
	values := DefaultIndex()
	values.Docs = docs
	cfg, err := ResolveIndex(values, FlagSet{"docs": true})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.NoColor {
		t.Fatal("RAGIMG_NO_COLOR did not disable color")
	}
}

func TestResolvePreviewAcceptsNonEmptyRagimgNoColor(t *testing.T) {
	t.Setenv("RAGIMG_NO_COLOR", "yes")
	values := DefaultPreview()
	values.Image = "diagram.png"
	cfg, err := ResolvePreview(values)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.NoColor {
		t.Fatal("RAGIMG_NO_COLOR did not disable preview color")
	}
}
