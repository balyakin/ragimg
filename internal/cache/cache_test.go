package cache

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadRejectsCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected corrupt cache error")
	}
}

func TestLoadRejectsNewerVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	if err := os.WriteFile(path, []byte(`{"version":999,"entries":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected newer cache version error")
	}
}

func TestSaveAtomicDoesNotLeakAPIKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	file := New()
	file.Entries["key"] = Entry{
		CacheKey:      "key",
		ImageHash:     "image",
		ContextHash:   "context",
		Provider:      "openai",
		Model:         "gpt-5.4-mini",
		Detail:        "low",
		PromptVersion: "ragimg-default-v1",
		Caption:       "caption",
	}
	if err := file.SaveAtomic(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "sk-") || strings.Contains(strings.ToLower(string(data)), "api_key") {
		t.Fatalf("cache contains secret-looking data: %s", string(data))
	}
}
