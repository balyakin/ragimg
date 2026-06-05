package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/balyakin/ragimg/internal/fileutil"
	"github.com/balyakin/ragimg/internal/output"
	"gopkg.in/yaml.v3"
)

const (
	ProviderOpenAI = "openai"
	ProviderOllama = "ollama"

	DefaultOpenAIModel = "gpt-5.4-mini"
	DefaultOllamaModel = "llava"
	DefaultOllamaURL   = "http://localhost:11434"
)

type Index struct {
	Docs        string
	Output      string
	Format      string
	Include     []string
	Exclude     []string
	MaxImages   int
	Provider    string
	Model       string
	APIKey      string
	OllamaURL   string
	AllowHosts  []string
	Workers     int
	Timeout     time.Duration
	Detail      string
	PromptFile  string
	PricingFile string
	Cache       string
	NoCache     bool
	Resume      string
	NoResume    bool
	Dedup       bool
	Verbose     bool
	Quiet       bool
	NoColor     bool
	Log         string
	LogFormat   string
	DryRun      bool
	FailOnError bool
	Config      string
	Args        []string
}

type Preview struct {
	Image      string
	Context    string
	Alt        string
	Provider   string
	Model      string
	APIKey     string
	OllamaURL  string
	Detail     string
	PromptFile string
	Timeout    time.Duration
	NoColor    bool
	DryRun     bool
}

type Report struct {
	Input         string
	Output        string
	DocsRoot      string
	MaxEmbedBytes int64
	NoEmbedImages bool
	NoColor       bool
	Quiet         bool
}

type Stats struct {
	Input string
}

type FlagSet map[string]bool

func DefaultIndex() Index {
	return Index{
		Docs:      ".",
		Output:    "chunks.jsonl",
		Format:    output.FormatJSONL,
		Provider:  ProviderOpenAI,
		OllamaURL: DefaultOllamaURL,
		Timeout:   30 * time.Second,
		Detail:    "low",
		Cache:     ".ragimg-cache.json",
		Resume:    ".ragimg-progress.json",
		Dedup:     true,
		LogFormat: "text",
	}
}

func ResolveIndex(flagValues Index, changed FlagSet) (Index, error) {
	cfg := DefaultIndex()
	configPath, configExplicit, err := selectConfigPath(flagValues.Config, changed["config"])
	if err != nil {
		return cfg, err
	}
	if configPath != "" {
		if err := applyConfigFile(&cfg, configPath, configExplicit); err != nil {
			return cfg, err
		}
		cfg.Config = configPath
	}
	applyIndexEnv(&cfg, changed)
	applyIndexFlags(&cfg, flagValues, changed)
	if err := validateProvider(cfg.Provider); err != nil {
		return cfg, err
	}
	if err := validateDetail(cfg.Detail); err != nil {
		return cfg, err
	}
	applyProviderSecretEnv(&cfg, changed)
	resolveProviderDefaults(&cfg, changed["model"], changed["detail"], changed["workers"])
	if err := validateIndex(&cfg); err != nil {
		return cfg, err
	}
	if err := resolveIndexPaths(&cfg, changed["docs"]); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func DefaultPreview() Preview {
	return Preview{
		Provider:  ProviderOpenAI,
		OllamaURL: DefaultOllamaURL,
		Timeout:   30 * time.Second,
		Detail:    "low",
	}
}

func ResolvePreview(v Preview) (Preview, error) {
	if v.Provider == "" {
		v.Provider = ProviderOpenAI
	}
	if v.OllamaURL == "" {
		v.OllamaURL = DefaultOllamaURL
	}
	if v.Timeout == 0 {
		v.Timeout = 30 * time.Second
	}
	if v.Detail == "" {
		v.Detail = "low"
	}
	if err := validateProvider(v.Provider); err != nil {
		return v, err
	}
	if err := validateDetail(v.Detail); err != nil {
		return v, err
	}
	if v.Provider == ProviderOpenAI && v.Model == "" {
		v.Model = DefaultOpenAIModel
	}
	if v.Provider == ProviderOllama {
		if v.Model == "" {
			v.Model = DefaultOllamaModel
		}
		v.Detail = "auto"
	}
	if v.APIKey == "" && v.Provider == ProviderOpenAI {
		v.APIKey = os.Getenv("OPENAI_API_KEY")
	}
	if noColorEnvSet() {
		v.NoColor = true
	}
	if v.Image == "" {
		return v, fmt.Errorf("--image is required")
	}
	if v.Timeout <= 0 {
		return v, fmt.Errorf("--timeout must be positive")
	}
	return v, nil
}

func DefaultReport() Report {
	return Report{Input: "chunks.jsonl", Output: "ragimg-report.html", MaxEmbedBytes: 2_097_152}
}

func ResolveReport(v Report) (Report, error) {
	if v.Input == "" {
		v.Input = "chunks.jsonl"
	}
	if v.Output == "" {
		v.Output = "ragimg-report.html"
	}
	if v.MaxEmbedBytes == 0 {
		v.MaxEmbedBytes = 2_097_152
	}
	if v.MaxEmbedBytes < 0 {
		return v, fmt.Errorf("--max-embed-bytes must be non-negative")
	}
	return v, nil
}

func ResolveStats(v Stats) (Stats, error) {
	if v.Input == "" {
		return v, fmt.Errorf("input path is required")
	}
	return v, nil
}

type durationValue struct {
	time.Duration
}

func (d *durationValue) UnmarshalYAML(value *yaml.Node) error {
	var s string
	if err := value.Decode(&s); err == nil {
		parsed, err := time.ParseDuration(s)
		if err != nil {
			return err
		}
		d.Duration = parsed
		return nil
	}
	var n int64
	if err := value.Decode(&n); err != nil {
		return err
	}
	d.Duration = time.Duration(n)
	return nil
}

type indexFile struct {
	Docs        *string        `yaml:"docs"`
	Output      *string        `yaml:"output"`
	Format      *string        `yaml:"format"`
	Include     []string       `yaml:"include"`
	Exclude     []string       `yaml:"exclude"`
	MaxImages   *int           `yaml:"max_images"`
	Provider    *string        `yaml:"provider"`
	Model       *string        `yaml:"model"`
	OllamaURL   *string        `yaml:"ollama_url"`
	AllowHosts  []string       `yaml:"allow_hosts"`
	Workers     *int           `yaml:"workers"`
	Timeout     *durationValue `yaml:"timeout"`
	Detail      *string        `yaml:"detail"`
	PromptFile  *string        `yaml:"prompt_file"`
	PricingFile *string        `yaml:"pricing_file"`
	Cache       *string        `yaml:"cache"`
	NoCache     *bool          `yaml:"no_cache"`
	Resume      *string        `yaml:"resume"`
	NoResume    *bool          `yaml:"no_resume"`
	Dedup       *bool          `yaml:"dedup"`
	Verbose     *bool          `yaml:"verbose"`
	Quiet       *bool          `yaml:"quiet"`
	NoColor     *bool          `yaml:"no_color"`
	Log         *string        `yaml:"log"`
	LogFormat   *string        `yaml:"log_format"`
	DryRun      *bool          `yaml:"dry_run"`
	FailOnError *bool          `yaml:"fail_on_error"`
}

func selectConfigPath(flagPath string, flagChanged bool) (string, bool, error) {
	if flagChanged {
		if flagPath == "" {
			return "", true, fmt.Errorf("--config cannot be empty")
		}
		return flagPath, true, nil
	}
	if env := os.Getenv("RAGIMG_CONFIG"); env != "" {
		return env, true, nil
	}
	if _, err := os.Stat(".ragimg.yaml"); err == nil {
		return ".ragimg.yaml", false, nil
	} else if err != nil && !os.IsNotExist(err) {
		return "", false, fmt.Errorf("read .ragimg.yaml: %w", err)
	}
	return "", false, nil
}

func applyConfigFile(cfg *Index, path string, explicit bool) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if explicit {
			return fmt.Errorf("read config %s: %w", path, err)
		}
		return nil
	}
	var f indexFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return fmt.Errorf("parse config %s: %w", path, err)
	}
	base := filepath.Dir(path)
	if f.Docs != nil {
		cfg.Docs = resolveConfigPath(base, *f.Docs)
	}
	if f.Output != nil {
		cfg.Output = resolveConfigPath(base, *f.Output)
	}
	if f.Format != nil {
		cfg.Format = *f.Format
	}
	if f.Include != nil {
		cfg.Include = append([]string(nil), f.Include...)
	}
	if f.Exclude != nil {
		cfg.Exclude = append([]string(nil), f.Exclude...)
	}
	if f.MaxImages != nil {
		cfg.MaxImages = *f.MaxImages
	}
	if f.Provider != nil {
		cfg.Provider = *f.Provider
	}
	if f.Model != nil {
		cfg.Model = *f.Model
	}
	if f.OllamaURL != nil {
		cfg.OllamaURL = *f.OllamaURL
	}
	if f.AllowHosts != nil {
		cfg.AllowHosts = append([]string(nil), f.AllowHosts...)
	}
	if f.Workers != nil {
		cfg.Workers = *f.Workers
	}
	if f.Timeout != nil {
		cfg.Timeout = f.Timeout.Duration
	}
	if f.Detail != nil {
		cfg.Detail = *f.Detail
	}
	if f.PromptFile != nil {
		cfg.PromptFile = resolveConfigPath(base, *f.PromptFile)
	}
	if f.PricingFile != nil {
		cfg.PricingFile = resolveConfigPath(base, *f.PricingFile)
	}
	if f.Cache != nil {
		cfg.Cache = resolveConfigPath(base, *f.Cache)
	}
	if f.NoCache != nil {
		cfg.NoCache = *f.NoCache
	}
	if f.Resume != nil {
		cfg.Resume = resolveConfigPath(base, *f.Resume)
	}
	if f.NoResume != nil {
		cfg.NoResume = *f.NoResume
	}
	if f.Dedup != nil {
		cfg.Dedup = *f.Dedup
	}
	if f.Verbose != nil {
		cfg.Verbose = *f.Verbose
	}
	if f.Quiet != nil {
		cfg.Quiet = *f.Quiet
	}
	if f.NoColor != nil {
		cfg.NoColor = *f.NoColor
	}
	if f.Log != nil {
		cfg.Log = resolveConfigPath(base, *f.Log)
	}
	if f.LogFormat != nil {
		cfg.LogFormat = *f.LogFormat
	}
	if f.DryRun != nil {
		cfg.DryRun = *f.DryRun
	}
	if f.FailOnError != nil {
		cfg.FailOnError = *f.FailOnError
	}
	return nil
}

func applyIndexEnv(cfg *Index, changed FlagSet) {
	if !changed["cache"] {
		if env := os.Getenv("RAGIMG_CACHE"); env != "" {
			cfg.Cache = env
		}
	}
	if noColorEnvSet() {
		cfg.NoColor = true
	}
}

func noColorEnvSet() bool {
	return os.Getenv("NO_COLOR") != "" || os.Getenv("RAGIMG_NO_COLOR") != ""
}

func applyProviderSecretEnv(cfg *Index, changed FlagSet) {
	if changed["api-key"] || cfg.Provider != ProviderOpenAI || cfg.APIKey != "" {
		return
	}
	cfg.APIKey = os.Getenv("OPENAI_API_KEY")
}

func applyIndexFlags(cfg *Index, v Index, changed FlagSet) {
	if changed["docs"] {
		cfg.Docs = v.Docs
	}
	if changed["output"] {
		cfg.Output = v.Output
	}
	if changed["format"] {
		cfg.Format = v.Format
	}
	if changed["include"] {
		cfg.Include = append([]string(nil), v.Include...)
	}
	if changed["exclude"] {
		cfg.Exclude = append([]string(nil), v.Exclude...)
	}
	if changed["max-images"] {
		cfg.MaxImages = v.MaxImages
	}
	if changed["provider"] {
		cfg.Provider = v.Provider
	}
	if changed["model"] {
		cfg.Model = v.Model
	}
	if changed["api-key"] {
		cfg.APIKey = v.APIKey
	}
	if changed["ollama-url"] {
		cfg.OllamaURL = v.OllamaURL
	}
	if changed["allow-hosts"] {
		cfg.AllowHosts = append([]string(nil), v.AllowHosts...)
	}
	if changed["workers"] {
		cfg.Workers = v.Workers
	}
	if changed["timeout"] {
		cfg.Timeout = v.Timeout
	}
	if changed["detail"] {
		cfg.Detail = v.Detail
	}
	if changed["prompt-file"] {
		cfg.PromptFile = v.PromptFile
	}
	if changed["pricing-file"] {
		cfg.PricingFile = v.PricingFile
	}
	if changed["cache"] {
		cfg.Cache = v.Cache
	}
	if changed["no-cache"] {
		cfg.NoCache = v.NoCache
	}
	if changed["resume"] {
		cfg.Resume = v.Resume
	}
	if changed["no-resume"] {
		cfg.NoResume = v.NoResume
	}
	if changed["dedup"] {
		cfg.Dedup = v.Dedup
	}
	if changed["verbose"] {
		cfg.Verbose = v.Verbose
	}
	if changed["quiet"] {
		cfg.Quiet = v.Quiet
	}
	if changed["no-color"] {
		cfg.NoColor = v.NoColor
	}
	if changed["log"] {
		cfg.Log = v.Log
	}
	if changed["log-format"] {
		cfg.LogFormat = v.LogFormat
	}
	if changed["dry-run"] {
		cfg.DryRun = v.DryRun
	}
	if changed["fail-on-error"] {
		cfg.FailOnError = v.FailOnError
	}
	cfg.Args = append([]string(nil), v.Args...)
}

func resolveProviderDefaults(cfg *Index, modelFlag, detailFlag, workersFlag bool) {
	if cfg.Provider == ProviderOllama {
		if cfg.Model == "" || !modelFlag && cfg.Model == DefaultOpenAIModel {
			cfg.Model = DefaultOllamaModel
		}
		cfg.Detail = "auto"
		if cfg.Workers == 0 && !workersFlag {
			cfg.Workers = 1
		}
		return
	}
	if cfg.Model == "" {
		cfg.Model = DefaultOpenAIModel
	}
	if cfg.Workers == 0 && !workersFlag {
		cfg.Workers = 4
	}
}

func validateIndex(cfg *Index) error {
	if err := validateProvider(cfg.Provider); err != nil {
		return err
	}
	if !output.ValidFormat(cfg.Format) {
		return fmt.Errorf("unknown output format %q", cfg.Format)
	}
	if err := validateDetail(cfg.Detail); err != nil {
		return err
	}
	if cfg.LogFormat != "text" && cfg.LogFormat != "json" {
		return fmt.Errorf("unknown log format %q", cfg.LogFormat)
	}
	if cfg.Workers < 1 {
		return fmt.Errorf("--workers must be at least 1")
	}
	if cfg.Timeout <= 0 {
		return fmt.Errorf("--timeout must be positive")
	}
	if cfg.MaxImages < 0 {
		return fmt.Errorf("--max-images must be non-negative")
	}
	for _, host := range cfg.AllowHosts {
		if strings.Contains(host, "://") || strings.Contains(host, ":") || strings.TrimSpace(host) == "" {
			return fmt.Errorf("--allow-hosts value %q must be a hostname without scheme or port", host)
		}
	}
	return nil
}

func validateProvider(provider string) error {
	if provider != ProviderOpenAI && provider != ProviderOllama {
		return fmt.Errorf("unknown provider %q", provider)
	}
	return nil
}

func validateDetail(detail string) error {
	switch detail {
	case "low", "high", "auto":
		return nil
	default:
		return fmt.Errorf("unknown detail %q", detail)
	}
}

func resolveIndexPaths(cfg *Index, docsFlag bool) error {
	docs, err := fileutil.AbsClean(cfg.Docs)
	if err != nil {
		return fmt.Errorf("resolve docs: %w", err)
	}
	if err := fileutil.EnsureDir(docs); err != nil {
		return fmt.Errorf("--docs must exist and be a directory: %w", err)
	}
	cfg.Docs = docs
	if cfg.Output != "-" {
		cfg.Output, err = fileutil.AbsClean(cfg.Output)
		if err != nil {
			return fmt.Errorf("resolve output: %w", err)
		}
	}
	if cfg.Cache != "" {
		cfg.Cache, err = fileutil.AbsClean(cfg.Cache)
		if err != nil {
			return fmt.Errorf("resolve cache: %w", err)
		}
	}
	if cfg.Resume != "" {
		cfg.Resume, err = fileutil.AbsClean(cfg.Resume)
		if err != nil {
			return fmt.Errorf("resolve resume: %w", err)
		}
	}
	if cfg.PromptFile != "" {
		cfg.PromptFile, err = fileutil.AbsClean(cfg.PromptFile)
		if err != nil {
			return fmt.Errorf("resolve prompt-file: %w", err)
		}
	}
	if cfg.PricingFile != "" {
		cfg.PricingFile, err = fileutil.AbsClean(cfg.PricingFile)
		if err != nil {
			return fmt.Errorf("resolve pricing-file: %w", err)
		}
	}
	if cfg.Log != "" {
		cfg.Log, err = fileutil.AbsClean(cfg.Log)
		if err != nil {
			return fmt.Errorf("resolve log: %w", err)
		}
	}
	return nil
}

func resolveConfigPath(base, value string) string {
	if value == "" || value == "-" || filepath.IsAbs(value) {
		return value
	}
	return filepath.Clean(filepath.Join(base, value))
}
