package run

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/balyakin/ragimg/internal/buildinfo"
	"github.com/balyakin/ragimg/internal/cache"
	"github.com/balyakin/ragimg/internal/config"
	"github.com/balyakin/ragimg/internal/estimate"
	"github.com/balyakin/ragimg/internal/fileutil"
	"github.com/balyakin/ragimg/internal/filter"
	"github.com/balyakin/ragimg/internal/hashutil"
	"github.com/balyakin/ragimg/internal/logging"
	"github.com/balyakin/ragimg/internal/manifest"
	"github.com/balyakin/ragimg/internal/output"
	"github.com/balyakin/ragimg/internal/parser"
	"github.com/balyakin/ragimg/internal/progress"
	"github.com/balyakin/ragimg/internal/vision"
)

type plannedImage struct {
	Result      filter.Result
	ContextHash string
	CacheKey    string
	CacheEntry  cache.Entry
	Cached      bool
	GroupFirst  int
}

type IndexResult struct {
	Summary Summary
	Code    int
}

const (
	cacheFlushEntryInterval = 50
	cacheFlushTimeInterval  = 30 * time.Second
)

func Index(ctx context.Context, cfg config.Index, io IO) (IndexResult, error) {
	if io.Stdout == nil {
		io.Stdout = os.Stdout
	}
	if io.Stderr == nil {
		io.Stderr = os.Stderr
	}
	started := time.Now().UTC()
	runID := newRunID(started)
	log, err := logging.New(cfg.Log, cfg.LogFormat)
	if err != nil {
		return IndexResult{Code: ExitUserError}, fmt.Errorf("open log: %w", err)
	}
	defer log.Close()
	log.Info("start", "index run started", map[string]any{"args": cfg.Args, "docs": cfg.Docs})

	runCtx, stopSignals := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	if cfg.NoCache && !cfg.Quiet {
		fmt.Fprintln(io.Stderr, "Warning: --no-cache disables cache and resume/progress behavior in v0.1.")
	}
	if cfg.NoResume {
		_ = os.Remove(cfg.Resume)
	}
	if cfg.Verbose && !cfg.Quiet && cfg.Provider == config.ProviderOllama {
		fmt.Fprintln(io.Stderr, "Warning: Ollama does not support OpenAI-style image detail; using detail=auto.")
	}

	cf := cache.New()
	if !cfg.NoCache {
		cf, err = cache.Load(cfg.Cache)
		if err != nil {
			return IndexResult{Code: ExitUserError}, err
		}
	}
	pf := progress.New(runID, cfg.Docs, absoluteOutputForProgress(cfg.Output), cfg.Provider, cfg.Model, cfg.Detail)
	if !cfg.NoCache && !cfg.NoResume {
		existing, err := progress.Load(cfg.Resume)
		if err != nil {
			return IndexResult{Code: ExitUserError}, err
		}
		if existing != nil {
			if existing.Matches(cfg.Docs, absoluteOutputForProgress(cfg.Output), cfg.Provider, cfg.Model, cfg.Detail) {
				pf = existing
				if pf.RunID == "" {
					pf.RunID = runID
				}
			} else if !cfg.Quiet {
				fmt.Fprintln(io.Stderr, "Warning: progress file does not match current run settings; starting a new run.")
			}
		}
	}

	files, parseErrors, refs, err := scanAndParse(cfg)
	if err != nil {
		return IndexResult{Code: ExitUserError}, err
	}
	summary := Summary{ScannedFiles: int64(len(files)), ImagesFound: int64(len(refs)), Output: cfg.Output, Cache: cfg.Cache}
	parseErrorCount := int64(len(parseErrors))
	for _, pe := range parseErrors {
		summary.Errors++
		log.Warn("parse", pe.Error(), nil)
		if cfg.Verbose && !cfg.Quiet {
			fmt.Fprintf(io.Stderr, "warning    %s    %v\n", fileutil.RelDisplay(cfg.Docs, pe.Path), pe.Err)
		}
	}

	planned, err := planImages(cfg, cf, pf, refs, io, log)
	if err != nil {
		return IndexResult{Code: ExitUserError}, err
	}
	for _, p := range planned {
		switch p.Result.Action {
		case filter.ActionSkipped:
			summary.Skipped++
		case filter.ActionCacheHit:
			summary.CacheHits++
		case filter.ActionDedupHit:
			summary.DedupHits++
		case filter.ActionQueued:
			summary.Processed++
		}
	}
	if cfg.DryRun {
		printDryRun(io.Stderr, estimate.Build(int(summary.ImagesFound), int(summary.Skipped), int(summary.DedupHits), int(summary.CacheHits), int(summary.Processed), cfg.Provider, cfg.Model, cfg.Detail, cfg.Workers, cfg.PricingFile))
		log.Info("dry-run", "dry run completed", anySummaryFields(summary))
		return IndexResult{Summary: summary, Code: ExitSuccess}, nil
	}
	if cfg.Provider == config.ProviderOpenAI && cfg.APIKey == "" && summary.Processed > 0 {
		return IndexResult{Summary: summary, Code: ExitUserError}, fmt.Errorf("API key required for openai provider. Set OPENAI_API_KEY, pass --api-key, use --dry-run, or run with --provider ollama")
	}

	template, err := vision.LoadPromptTemplate(cfg.PromptFile)
	if err != nil {
		return IndexResult{Code: ExitUserError}, err
	}
	client := newVisionClient(cfg, template)
	if client == nil {
		return IndexResult{Code: ExitUserError}, fmt.Errorf("unknown provider %q", cfg.Provider)
	}
	processed, interrupted := processQueued(runCtx, cfg, client, planned, cf, pf, io, log)
	providerErrorCount := int64(0)
	for index, cap := range processed {
		key := planned[index].CacheKey
		if cap.Error != nil {
			summary.Errors++
			providerErrorCount++
			pf.FailedKeys[key] = cap.Error.Error()
			log.Error("provider", cap.Error.Error(), map[string]any{"cache_key": key})
			continue
		}
		summary.Tokens += int64(cap.Tokens)
		pf.CompletedKeys[key] = true
		delete(pf.FailedKeys, key)
	}
	if !cfg.NoCache {
		if err := cf.SaveAtomic(cfg.Cache); err != nil {
			return IndexResult{Summary: summary, Code: ExitInternalError}, err
		}
	}
	if interrupted {
		if !cfg.NoCache {
			_ = pf.SaveAtomic(cfg.Resume)
		}
		return IndexResult{Summary: summary, Code: ExitInterrupted}, fmt.Errorf("interrupted by signal")
	}

	chunks, err := buildChunks(cfg, planned, processed)
	if err != nil {
		return IndexResult{Summary: summary, Code: ExitInternalError}, err
	}
	summary.WrittenChunks = int64(len(chunks))
	if err := writeOutputAndManifest(cfg, chunks, summary, started, runID, io); err != nil {
		return IndexResult{Summary: summary, Code: ExitUserError}, err
	}
	if !cfg.NoCache && cfg.Output != "-" {
		_ = os.Remove(cfg.Resume)
	}
	printSummary(io.Stderr, summary)
	log.Info("done", "index run completed", anySummaryFields(summary))
	if summary.Errors > 0 && cfg.FailOnError {
		if providerErrorCount == 0 && parseErrorCount > 0 {
			return IndexResult{Summary: summary, Code: ExitUserError}, nil
		}
		return IndexResult{Summary: summary, Code: ExitProviderError}, nil
	}
	return IndexResult{Summary: summary, Code: ExitSuccess}, nil
}

func scanAndParse(cfg config.Index) ([]string, []parser.ParseError, []parser.ImageRef, error) {
	files, err := scanDocuments(cfg.Docs, cfg.Include, cfg.Exclude)
	if err != nil {
		return nil, nil, nil, err
	}
	sort.Strings(files)
	var refs []parser.ImageRef
	var parseErrors []parser.ParseError
	for _, file := range files {
		parsed, err := parser.ParseFile(file)
		if err != nil {
			var pe parser.ParseError
			if errors.As(err, &pe) {
				parseErrors = append(parseErrors, pe)
			} else {
				parseErrors = append(parseErrors, parser.ParseError{Path: file, Err: err})
			}
			continue
		}
		refs = append(refs, parsed...)
	}
	return files, parseErrors, refs, nil
}

func planImages(cfg config.Index, cf *cache.File, pf *progress.File, refs []parser.ImageRef, io IO, log *logging.Logger) ([]plannedImage, error) {
	planned := make([]plannedImage, 0, len(refs))
	firstByKey := map[string]int{}
	warnedMissingProgressCache := map[string]bool{}
	scanPlan, err := buildScanPlan(cfg.Include, cfg.Exclude)
	if err != nil {
		return nil, err
	}
	for _, ref := range refs {
		allowed, reason := imageAllowedByPlan(cfg.Docs, ref.ImagePath, scanPlan)
		var result filter.Result
		if !allowed {
			result = filter.Result{Ref: ref, Action: filter.ActionSkipped, Reason: reason}
		} else {
			result = filter.Analyze(ref, cfg.Docs, cfg.AllowHosts)
		}
		item := plannedImage{Result: result, GroupFirst: -1}
		if result.Action != filter.ActionSkipped {
			contextHash, err := hashutil.ContextHash(ref)
			if err != nil {
				return nil, err
			}
			key, err := hashutil.CacheKey(result.ImageHash, contextHash, cfg.Provider, cfg.Model, cfg.Detail)
			if err != nil {
				return nil, err
			}
			item.ContextHash = contextHash
			item.CacheKey = key
			if !cfg.NoCache {
				if entry, ok := cf.Entries[key]; ok {
					item.Result.Action = filter.ActionCacheHit
					item.CacheEntry = entry
					item.Cached = true
				} else if pf != nil && pf.CompletedKeys[key] && !warnedMissingProgressCache[key] {
					warnedMissingProgressCache[key] = true
					msg := fmt.Sprintf("progress references completed cache key %s, but the cache entry is missing; queueing image again", shortKey(key))
					if !cfg.Quiet {
						fmt.Fprintln(io.Stderr, "Warning:", msg+".")
					}
					log.Warn("resume", msg, map[string]any{"cache_key": key})
				}
			}
			if item.Result.Action == filter.ActionQueued {
				if first, ok := firstByKey[key]; ok {
					if cfg.Dedup {
						item.GroupFirst = first
						item.Result.Action = filter.ActionDedupHit
						item.Result.Reason = "already described"
					} else {
						item.GroupFirst = len(planned)
					}
				} else {
					firstByKey[key] = len(planned)
					item.GroupFirst = len(planned)
				}
			}
		}
		planned = append(planned, item)
	}
	applyMaxImages(cfg.MaxImages, planned)
	if cfg.Verbose && !cfg.Quiet {
		for _, item := range planned {
			printDecision(io.Stderr, cfg.Docs, item.Result)
			log.Info("filter", item.Result.Action, map[string]any{"reason": item.Result.Reason, "image": item.Result.Ref.ImagePath})
		}
	}
	return planned, nil
}

func applyMaxImages(limit int, planned []plannedImage) {
	if limit <= 0 {
		return
	}
	selected := map[string]bool{}
	seen := 0
	for i := range planned {
		if planned[i].Result.Action != filter.ActionQueued {
			continue
		}
		if seen >= limit {
			planned[i].Result.Action = filter.ActionSkipped
			planned[i].Result.Reason = "max-images limit"
			continue
		}
		selected[planned[i].CacheKey] = true
		seen++
	}
	for i := range planned {
		if planned[i].Result.Action == filter.ActionDedupHit && !selected[planned[i].CacheKey] {
			planned[i].Result.Action = filter.ActionSkipped
			planned[i].Result.Reason = "max-images limit"
		}
	}
}

func processQueued(ctx context.Context, cfg config.Index, client vision.Client, planned []plannedImage, cf *cache.File, pf *progress.File, io IO, log *logging.Logger) (map[int]vision.Caption, bool) {
	type job struct {
		index int
		item  plannedImage
	}
	jobs := make(chan job)
	results := make(chan struct {
		index int
		cap   vision.Caption
	})
	queued := queuedJobs(planned, cfg.Dedup)
	var wg sync.WaitGroup
	for i := 0; i < cfg.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				if ctx.Err() != nil {
					results <- struct {
						index int
						cap   vision.Caption
					}{j.index, vision.Caption{Ref: j.item.Result.Ref, Provider: cfg.Provider, Model: cfg.Model, Detail: cfg.Detail, Error: ctx.Err()}}
					continue
				}
				requestCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
				cap := client.Describe(requestCtx, j.item.Result.Ref)
				cancel()
				results <- struct {
					index int
					cap   vision.Caption
				}{j.index, cap}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, j := range queued {
			select {
			case <-ctx.Done():
				return
			case jobs <- j:
			}
		}
	}()
	go func() {
		wg.Wait()
		close(results)
	}()

	out := map[int]vision.Caption{}
	newEntries := 0
	lastCacheFlush := time.Now()
	for r := range results {
		out[r.index] = r.cap
		if r.cap.Error != nil {
			if cfg.Verbose && !cfg.Quiet {
				fmt.Fprintf(io.Stderr, "error      %s    %v\n", fileutil.RelDisplay(cfg.Docs, r.cap.Ref.ImagePath), r.cap.Error)
			}
			continue
		}
		item := planned[r.index]
		now := time.Now().UTC()
		entry := cache.Entry{
			CacheKey:      item.CacheKey,
			ImageHash:     item.Result.ImageHash,
			ContextHash:   item.ContextHash,
			SourceFile:    fileutil.RelDisplay(cfg.Docs, item.Result.Ref.SourceFile),
			ImagePath:     fileutil.RelDisplay(cfg.Docs, item.Result.Ref.ImagePath),
			Provider:      cfg.Provider,
			Model:         cfg.Model,
			Detail:        cfg.Detail,
			PromptVersion: hashutil.PromptVersion,
			Caption:       r.cap.Text,
			Tokens:        r.cap.Tokens,
			CreatedAt:     now.Format(time.RFC3339),
		}
		cf.Entries[item.CacheKey] = entry
		newEntries++
		if !cfg.NoCache && shouldFlushCache(newEntries, now, lastCacheFlush) {
			if err := cf.SaveAtomic(cfg.Cache); err != nil {
				log.Warn("cache", err.Error(), nil)
			}
			lastCacheFlush = now
		}
	}
	return out, ctx.Err() != nil
}

func shouldFlushCache(newEntries int, now time.Time, lastFlush time.Time) bool {
	if newEntries <= 0 {
		return false
	}
	if newEntries%cacheFlushEntryInterval == 0 {
		return true
	}
	return now.Sub(lastFlush) >= cacheFlushTimeInterval
}

func queuedJobs(planned []plannedImage, dedup bool) []struct {
	index int
	item  plannedImage
} {
	seen := map[string]bool{}
	var jobs []struct {
		index int
		item  plannedImage
	}
	for i, item := range planned {
		if item.Result.Action != filter.ActionQueued {
			continue
		}
		if dedup {
			if seen[item.CacheKey] {
				continue
			}
			seen[item.CacheKey] = true
		}
		jobs = append(jobs, struct {
			index int
			item  plannedImage
		}{i, item})
	}
	return jobs
}

func buildChunks(cfg config.Index, planned []plannedImage, processed map[int]vision.Caption) ([]output.Chunk, error) {
	indexedAt := time.Now().UTC().Format(time.RFC3339)
	var chunks []output.Chunk
	for i, item := range planned {
		if item.Result.Action == filter.ActionSkipped {
			continue
		}
		entry := item.CacheEntry
		cached := item.Cached
		if !cached {
			sourceIndex := i
			if item.Result.Action == filter.ActionDedupHit {
				sourceIndex = item.GroupFirst
			}
			cap, ok := processed[sourceIndex]
			if !ok || cap.Error != nil {
				continue
			}
			entry = cache.Entry{
				CacheKey: item.CacheKey,
				Caption:  cap.Text,
				Tokens:   cap.Tokens,
				Provider: cfg.Provider,
				Model:    cfg.Model,
				Detail:   cfg.Detail,
			}
		}
		sourceFile := fileutil.RelDisplay(cfg.Docs, item.Result.Ref.SourceFile)
		imagePath := fileutil.RelDisplay(cfg.Docs, item.Result.Ref.ImagePath)
		id, err := hashutil.ChunkID(sourceFile, item.Result.Ref.OriginalPath, item.Result.Ref.ReferenceIndex, item.CacheKey)
		if err != nil {
			return nil, err
		}
		chunks = append(chunks, output.Chunk{
			ID:   id,
			Text: entry.Caption,
			Metadata: output.Metadata{
				ChunkType:      "image_caption",
				SourceFile:     sourceFile,
				SourceType:     item.Result.Ref.SourceType,
				ImagePath:      imagePath,
				OriginalPath:   item.Result.Ref.OriginalPath,
				IsRemote:       item.Result.Ref.IsRemote,
				AltText:        item.Result.Ref.AltText,
				Title:          item.Result.Ref.Title,
				SectionHeading: item.Result.Ref.SectionHeading,
				HeadingPath:    item.Result.Ref.HeadingPath,
				ContextBefore:  item.Result.Ref.ContextBefore,
				ContextAfter:   item.Result.Ref.ContextAfter,
				Provider:       cfg.Provider,
				Model:          cfg.Model,
				Detail:         cfg.Detail,
				ImageHash:      item.Result.ImageHash,
				CacheKey:       item.CacheKey,
				Cached:         cached,
				IndexedAt:      indexedAt,
			},
		})
	}
	return chunks, nil
}

func writeOutputAndManifest(cfg config.Index, chunks []output.Chunk, summary Summary, started time.Time, runID string, io IO) error {
	w, err := output.NewWriter(cfg.Format, cfg.Output, io.Stdout)
	if err != nil {
		return err
	}
	for _, chunk := range chunks {
		if err := w.WriteChunk(chunk); err != nil {
			_ = w.CloseAbort()
			return err
		}
	}
	sum, err := w.CloseSuccess()
	if err != nil {
		return err
	}
	if cfg.Output == "-" {
		return nil
	}
	m := manifest.File{
		Version:        1,
		Tool:           buildinfo.ToolName,
		RunID:          runID,
		Args:           cfg.Args,
		ResolvedConfig: redactedConfig(cfg),
		DocsRoot:       cfg.Docs,
		DocsGitCommit:  gitCommit(cfg.Docs),
		OutputPath:     cfg.Output,
		OutputSHA256:   sum,
		StartedAt:      started.Format(time.RFC3339),
		FinishedAt:     time.Now().UTC().Format(time.RFC3339),
		Summary:        summaryFields(summary),
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return fileutil.WriteFileAtomic(cfg.Output+".run.json", data, 0o644)
}

func newVisionClient(cfg config.Index, template string) vision.Client {
	switch cfg.Provider {
	case config.ProviderOpenAI:
		return vision.NewOpenAI(cfg.APIKey, cfg.Model, cfg.Detail, template, cfg.Timeout)
	case config.ProviderOllama:
		return vision.NewOllama(cfg.OllamaURL, cfg.Model, template, cfg.Timeout)
	default:
		return nil
	}
}

func printDryRun(w io.Writer, s estimate.Summary) {
	fmt.Fprintf(w, "Images found:       %6d\n", s.ImagesFound)
	fmt.Fprintf(w, "Skipped:            %6d\n", s.Skipped)
	fmt.Fprintf(w, "Dedup hits:         %6d\n", s.DedupHits)
	fmt.Fprintf(w, "Cache hits:         %6d\n", s.CacheHits)
	fmt.Fprintf(w, "Would process:      %6d\n", s.WouldProcess)
	fmt.Fprintf(w, "Provider:           %6s\n", s.Provider)
	fmt.Fprintf(w, "Model:              %6s\n", s.Model)
	fmt.Fprintf(w, "Detail:             %6s\n", s.Detail)
	fmt.Fprintf(w, "Estimated input:    %6d image tokens\n", s.EstimatedInputTokens)
	fmt.Fprintf(w, "Estimated output:   %6d text tokens\n", s.EstimatedOutputTokens)
	fmt.Fprintf(w, "Estimated cost:     %s\n", s.CostLine)
	fmt.Fprintf(w, "Estimated time:     %s\n", s.TimeLine)
}

func printSummary(w io.Writer, s Summary) {
	fmt.Fprintln(w, "Done")
	fmt.Fprintf(w, "Scanned files:      %6d\n", s.ScannedFiles)
	fmt.Fprintf(w, "Images found:       %6d\n", s.ImagesFound)
	fmt.Fprintf(w, "Skipped:            %6d\n", s.Skipped)
	fmt.Fprintf(w, "Cache hits:         %6d\n", s.CacheHits)
	fmt.Fprintf(w, "Dedup hits:         %6d\n", s.DedupHits)
	fmt.Fprintf(w, "Processed:          %6d\n", s.Processed)
	fmt.Fprintf(w, "Written chunks:     %6d\n", s.WrittenChunks)
	fmt.Fprintf(w, "Errors:             %6d\n", s.Errors)
	fmt.Fprintf(w, "Tokens:             %6d\n", s.Tokens)
	if s.Output != "" {
		fmt.Fprintf(w, "Output:       %s\n", s.Output)
	}
	if s.Cache != "" {
		fmt.Fprintf(w, "Cache:        %s\n", s.Cache)
	}
}

func printDecision(w io.Writer, docsRoot string, result filter.Result) {
	path := fileutil.RelDisplay(docsRoot, result.Ref.ImagePath)
	reason := result.Reason
	if reason == "" {
		switch result.Action {
		case filter.ActionQueued:
			if result.Width > 0 {
				reason = fmt.Sprintf("image, %s, %dx%d", humanBytes(result.FileSize), result.Width, result.Height)
			} else {
				reason = "remote image"
			}
		case filter.ActionCacheHit:
			reason = "unchanged"
		}
	}
	fmt.Fprintf(w, "%-10s %s    %s\n", result.Action, path, reason)
}

func humanBytes(n int64) string {
	if n >= 1024*1024 {
		return fmt.Sprintf("%.1f MiB", float64(n)/(1024*1024))
	}
	return fmt.Sprintf("%.0f KiB", float64(n)/1024)
}

func summaryFields(s Summary) map[string]int64 {
	return map[string]int64{
		"scanned_files":  s.ScannedFiles,
		"images_found":   s.ImagesFound,
		"skipped":        s.Skipped,
		"cache_hits":     s.CacheHits,
		"dedup_hits":     s.DedupHits,
		"processed":      s.Processed,
		"written_chunks": s.WrittenChunks,
		"errors":         s.Errors,
		"tokens":         s.Tokens,
	}
}

func anySummaryFields(s Summary) map[string]any {
	out := map[string]any{}
	for k, v := range summaryFields(s) {
		out[k] = v
	}
	return out
}

func redactedConfig(cfg config.Index) map[string]any {
	return map[string]any{
		"docs":          cfg.Docs,
		"output":        cfg.Output,
		"format":        cfg.Format,
		"include":       cfg.Include,
		"exclude":       cfg.Exclude,
		"max_images":    cfg.MaxImages,
		"provider":      cfg.Provider,
		"model":         cfg.Model,
		"ollama_url":    cfg.OllamaURL,
		"allow_hosts":   cfg.AllowHosts,
		"workers":       cfg.Workers,
		"timeout":       cfg.Timeout.String(),
		"detail":        cfg.Detail,
		"prompt_file":   cfg.PromptFile,
		"pricing_file":  cfg.PricingFile,
		"cache":         cfg.Cache,
		"no_cache":      cfg.NoCache,
		"resume":        cfg.Resume,
		"no_resume":     cfg.NoResume,
		"dedup":         cfg.Dedup,
		"verbose":       cfg.Verbose,
		"quiet":         cfg.Quiet,
		"no_color":      cfg.NoColor,
		"log":           cfg.Log,
		"log_format":    cfg.LogFormat,
		"dry_run":       cfg.DryRun,
		"fail_on_error": cfg.FailOnError,
	}
}

func newRunID(t time.Time) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s-%d", t.Format(time.RFC3339Nano), os.Getpid())))
	return "run_" + hex.EncodeToString(sum[:])[:16]
}

func absoluteOutputForProgress(path string) string {
	if path == "-" {
		return "-"
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return filepath.Clean(abs)
}

func gitCommit(root string) string {
	cmd := exec.Command("git", "-C", root, "rev-parse", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func shortKey(key string) string {
	if len(key) <= 12 {
		return key
	}
	return key[:12]
}
