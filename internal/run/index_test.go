package run

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/balyakin/ragimg/internal/cache"
	"github.com/balyakin/ragimg/internal/config"
	"github.com/balyakin/ragimg/internal/filter"
	"github.com/balyakin/ragimg/internal/hashutil"
	"github.com/balyakin/ragimg/internal/logging"
	"github.com/balyakin/ragimg/internal/manifest"
	"github.com/balyakin/ragimg/internal/output"
	"github.com/balyakin/ragimg/internal/parser"
	"github.com/balyakin/ragimg/internal/progress"
)

func TestPlanImagesWarnsWhenProgressCompletedKeyMissingCacheEntry(t *testing.T) {
	ref := parser.ImageRef{
		ImagePath:    "https://example.com/diagram.png",
		OriginalPath: "https://example.com/diagram.png",
		IsRemote:     true,
	}
	contextHash, err := hashutil.ContextHash(ref)
	if err != nil {
		t.Fatal(err)
	}
	cacheKey, err := hashutil.CacheKey(hashutil.SHA256HexString("https://example.com/diagram.png"), contextHash, config.ProviderOpenAI, config.DefaultOpenAIModel, "low")
	if err != nil {
		t.Fatal(err)
	}

	cfg := config.DefaultIndex()
	cfg.Docs = t.TempDir()
	cfg.Model = config.DefaultOpenAIModel
	cfg.Workers = 4

	progressFile := progress.New("run", cfg.Docs, "chunks.jsonl", cfg.Provider, cfg.Model, cfg.Detail)
	progressFile.CompletedKeys[cacheKey] = true
	log, err := logging.New("", "text")
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	planned, err := planImages(cfg, cache.New(), progressFile, []parser.ImageRef{ref}, IO{Stderr: &stderr}, log)
	if err != nil {
		t.Fatal(err)
	}
	if len(planned) != 1 || planned[0].Result.Action != "queued" {
		t.Fatalf("expected missing cache entry to remain queued, got %+v", planned)
	}
	if !strings.Contains(stderr.String(), "cache entry is missing") {
		t.Fatalf("expected warning, got %q", stderr.String())
	}
}

func TestPlanImagesDedupFalseCountsDuplicateProviderRequestsForMaxImages(t *testing.T) {
	cfg := config.DefaultIndex()
	cfg.Docs = t.TempDir()
	cfg.Model = config.DefaultOpenAIModel
	cfg.Workers = 4
	cfg.Dedup = false
	cfg.MaxImages = 1
	ref := parser.ImageRef{
		ImagePath:    "https://example.com/diagram.png",
		OriginalPath: "https://example.com/diagram.png",
		IsRemote:     true,
	}
	refs := []parser.ImageRef{ref, ref}
	refs[1].ReferenceIndex = 1
	log, err := logging.New("", "text")
	if err != nil {
		t.Fatal(err)
	}
	planned, err := planImages(cfg, cache.New(), progress.New("run", cfg.Docs, "chunks.jsonl", cfg.Provider, cfg.Model, cfg.Detail), refs, IO{}, log)
	if err != nil {
		t.Fatal(err)
	}
	if len(planned) != 2 {
		t.Fatalf("expected 2 planned refs, got %d", len(planned))
	}
	if planned[0].Result.Action != "queued" {
		t.Fatalf("expected first duplicate queued, got %+v", planned[0].Result)
	}
	if planned[1].Result.Action != "skipped" || planned[1].Result.Reason != "max-images limit" {
		t.Fatalf("expected second duplicate to count against max-images, got %+v", planned[1].Result)
	}
}

func TestQueuedJobsHonorsDedupFlag(t *testing.T) {
	planned := []plannedImage{
		{CacheKey: "same", Result: filterResult("queued")},
		{CacheKey: "same", Result: filterResult("queued")},
	}
	if got := len(queuedJobs(planned, true)); got != 1 {
		t.Fatalf("dedup=true queued jobs = %d, want 1", got)
	}
	if got := len(queuedJobs(planned, false)); got != 2 {
		t.Fatalf("dedup=false queued jobs = %d, want 2", got)
	}
}

func TestShouldFlushCacheByEntryCountOrTime(t *testing.T) {
	lastFlush := time.Unix(100, 0)
	if !shouldFlushCache(cacheFlushEntryInterval, lastFlush, lastFlush) {
		t.Fatal("cache flush was not triggered by entry count")
	}
	if !shouldFlushCache(1, lastFlush.Add(cacheFlushTimeInterval), lastFlush) {
		t.Fatal("cache flush was not triggered by elapsed time")
	}
	if shouldFlushCache(0, lastFlush.Add(cacheFlushTimeInterval), lastFlush) {
		t.Fatal("cache flush triggered without new entries")
	}
}

func TestIndexDryRunOutputDashKeepsStdoutEmpty(t *testing.T) {
	dir := t.TempDir()
	cfg := config.DefaultIndex()
	cfg.Docs = dir
	cfg.Output = "-"
	cfg.Cache = filepath.Join(dir, "cache.json")
	cfg.Resume = filepath.Join(dir, "progress.json")
	cfg.DryRun = true
	cfg.Model = config.DefaultOpenAIModel
	cfg.Workers = 4
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	result, err := Index(context.Background(), cfg, IO{Stdout: &stdout, Stderr: &stderr})
	if err != nil {
		t.Fatal(err)
	}
	if result.Code != ExitSuccess {
		t.Fatalf("code = %d, want %d", result.Code, ExitSuccess)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout must stay empty for dry-run output dash, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "Images found:") {
		t.Fatalf("dry-run summary was not written to stderr: %q", stderr.String())
	}
}

func TestWriteOutputAndManifestRedactsConfigAndStoresSHA(t *testing.T) {
	dir := t.TempDir()
	cfg := config.DefaultIndex()
	cfg.Docs = dir
	cfg.Output = filepath.Join(dir, "chunks.jsonl")
	cfg.Model = config.DefaultOpenAIModel
	cfg.APIKey = "sk-secret"
	chunks := []output.Chunk{
		{
			ID:   "img_test",
			Text: "caption",
			Metadata: output.Metadata{
				ChunkType:    "image_caption",
				SourceFile:   "README.md",
				SourceType:   "markdown",
				ImagePath:    "images/diagram.png",
				OriginalPath: "images/diagram.png",
				Provider:     config.ProviderOpenAI,
				Model:        config.DefaultOpenAIModel,
				Detail:       "low",
				ImageHash:    "image_hash",
				CacheKey:     "cache_key",
				IndexedAt:    "2026-06-05T00:00:00Z",
			},
		},
	}
	err := writeOutputAndManifest(cfg, chunks, Summary{WrittenChunks: 1}, time.Unix(100, 0), "run_test", IO{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(cfg.Output + ".run.json")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "sk-secret") {
		t.Fatalf("manifest leaked API key: %s", string(data))
	}
	var file manifest.File
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if file.OutputSHA256 == "" {
		t.Fatalf("manifest missing output SHA: %+v", file)
	}
	if file.ResolvedConfig["model"] != config.DefaultOpenAIModel {
		t.Fatalf("manifest missing resolved model: %+v", file.ResolvedConfig)
	}
}

func filterResult(action string) filter.Result {
	return filter.Result{Action: action}
}
