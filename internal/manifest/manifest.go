package manifest

type File struct {
	Version        int              `json:"version"`
	Tool           string           `json:"tool"`
	RunID          string           `json:"run_id"`
	Args           []string         `json:"args"`
	ResolvedConfig map[string]any   `json:"resolved_config"`
	DocsRoot       string           `json:"docs_root"`
	DocsGitCommit  string           `json:"docs_git_commit,omitempty"`
	OutputPath     string           `json:"output_path"`
	OutputSHA256   string           `json:"output_sha256"`
	StartedAt      string           `json:"started_at"`
	FinishedAt     string           `json:"finished_at"`
	Summary        map[string]int64 `json:"summary"`
}
