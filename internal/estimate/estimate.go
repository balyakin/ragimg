package estimate

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

type Summary struct {
	ImagesFound           int
	Skipped               int
	DedupHits             int
	CacheHits             int
	WouldProcess          int
	Provider              string
	Model                 string
	Detail                string
	Workers               int
	EstimatedInputTokens  int64
	EstimatedOutputTokens int64
	CostLine              string
	TimeLine              string
}

type Pricing map[string]map[string]Price

type Price struct {
	InputPerMillion  float64 `yaml:"input_per_million"`
	OutputPerMillion float64 `yaml:"output_per_million"`
	CheckedAt        string  `yaml:"checked_at"`
}

func Build(imagesFound, skipped, dedupHits, cacheHits, wouldProcess int, provider, model, detail string, workers int, pricingFile string) Summary {
	inputTokens := int64(wouldProcess) * 283
	outputTokens := int64(wouldProcess) * 500
	s := Summary{
		ImagesFound:           imagesFound,
		Skipped:               skipped,
		DedupHits:             dedupHits,
		CacheHits:             cacheHits,
		WouldProcess:          wouldProcess,
		Provider:              provider,
		Model:                 model,
		Detail:                detail,
		Workers:               workers,
		EstimatedInputTokens:  inputTokens,
		EstimatedOutputTokens: outputTokens,
		CostLine:              fmt.Sprintf("pricing table not configured for %s; run with --pricing-file to enable dollar estimates", model),
		TimeLine:              fmt.Sprintf("about %s with %d workers", estimateDuration(wouldProcess, workers), workers),
	}
	if pricingFile != "" {
		if p, err := LoadPricing(pricingFile); err == nil {
			if pp, ok := p[provider][model]; ok {
				cost := float64(inputTokens)/1_000_000*pp.InputPerMillion + float64(outputTokens)/1_000_000*pp.OutputPerMillion
				s.CostLine = fmt.Sprintf("$%.4f using pricing checked at %s", cost, pp.CheckedAt)
			}
		}
	}
	return s
}

func LoadPricing(path string) (Pricing, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p Pricing
	if err := yaml.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	return p, nil
}

func estimateDuration(images, workers int) time.Duration {
	if workers < 1 {
		workers = 1
	}
	seconds := (images + workers - 1) / workers
	if seconds < 1 && images > 0 {
		seconds = 1
	}
	return time.Duration(seconds) * time.Second
}
