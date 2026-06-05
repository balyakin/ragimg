package run

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"unicode/utf8"

	"github.com/balyakin/ragimg/internal/config"
	"github.com/balyakin/ragimg/internal/manifest"
	"github.com/balyakin/ragimg/internal/output"
)

func Stats(cfg config.Stats, ioStreams IO) (int, error) {
	if ioStreams.Stdout == nil {
		ioStreams.Stdout = os.Stdout
	}
	if ioStreams.Stderr == nil {
		ioStreams.Stderr = os.Stderr
	}
	if ioStreams.Stdin == nil {
		ioStreams.Stdin = os.Stdin
	}
	chunks, err := output.ReadChunks(cfg.Input, ioStreams.Stdin)
	if err != nil {
		return ExitUserError, err
	}
	total := len(chunks)
	images := map[string]bool{}
	models := map[string]int{}
	sources := map[string]int{}
	var dates []string
	var captionRunes int
	for _, c := range chunks {
		images[c.Metadata.ImagePath] = true
		models[c.Metadata.Provider+"/"+c.Metadata.Model+"/"+c.Metadata.Detail]++
		sources[c.Metadata.SourceFile]++
		if c.Metadata.IndexedAt != "" {
			dates = append(dates, c.Metadata.IndexedAt)
		}
		captionRunes += utf8.RuneCountInString(c.Text)
	}
	sort.Strings(dates)
	avg := 0
	if total > 0 {
		avg = captionRunes / total
	}
	fmt.Fprintf(ioStreams.Stdout, "Total chunks:          %d\n", total)
	fmt.Fprintf(ioStreams.Stdout, "Unique images:         %d\n", len(images))
	fmt.Fprintf(ioStreams.Stdout, "Average caption chars: %d\n", avg)
	if len(dates) > 0 {
		fmt.Fprintf(ioStreams.Stdout, "Date range:            %s to %s\n", dates[0], dates[len(dates)-1])
	} else {
		fmt.Fprintf(ioStreams.Stdout, "Date range:            n/a\n")
	}
	fmt.Fprintln(ioStreams.Stdout, "Models:")
	for _, kv := range sortedCounts(models, 20) {
		fmt.Fprintf(ioStreams.Stdout, "  %s: %d\n", kv.Key, kv.Count)
	}
	fmt.Fprintln(ioStreams.Stdout, "Top source files:")
	for _, kv := range sortedCounts(sources, 10) {
		fmt.Fprintf(ioStreams.Stdout, "  %s: %d\n", kv.Key, kv.Count)
	}
	if cfg.Input != "-" {
		if m, err := readManifest(cfg.Input + ".run.json"); err == nil && m != nil {
			if errorsCount, ok := m.Summary["errors"]; ok {
				fmt.Fprintf(ioStreams.Stdout, "Run errors:            %d\n", errorsCount)
			}
		}
	}
	return ExitSuccess, nil
}

func readManifest(path string) (*manifest.File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m manifest.File
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

type countKV struct {
	Key   string
	Count int
}

func sortedCounts(m map[string]int, limit int) []countKV {
	items := make([]countKV, 0, len(m))
	for k, v := range m {
		items = append(items, countKV{k, v})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Count == items[j].Count {
			return items[i].Key < items[j].Key
		}
		return items[i].Count > items[j].Count
	})
	if len(items) > limit {
		return items[:limit]
	}
	return items
}
