package progress

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/balyakin/ragimg/internal/fileutil"
)

const Version = 1

type File struct {
	Version       int               `json:"version"`
	RunID         string            `json:"run_id"`
	DocsRoot      string            `json:"docs_root"`
	OutputPath    string            `json:"output_path"`
	Provider      string            `json:"provider"`
	Model         string            `json:"model"`
	Detail        string            `json:"detail"`
	CompletedKeys map[string]bool   `json:"completed_keys"`
	FailedKeys    map[string]string `json:"failed_keys"`
	UpdatedAt     string            `json:"updated_at"`
}

func New(runID, docsRoot, outputPath, provider, model, detail string) *File {
	return &File{
		Version:       Version,
		RunID:         runID,
		DocsRoot:      docsRoot,
		OutputPath:    outputPath,
		Provider:      provider,
		Model:         model,
		Detail:        detail,
		CompletedKeys: map[string]bool{},
		FailedKeys:    map[string]string{},
	}
}

func Load(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read progress: %w", err)
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse progress: %w", err)
	}
	if f.Version > Version {
		return nil, fmt.Errorf("progress version %d is newer than supported version %d", f.Version, Version)
	}
	if f.CompletedKeys == nil {
		f.CompletedKeys = map[string]bool{}
	}
	if f.FailedKeys == nil {
		f.FailedKeys = map[string]string{}
	}
	return &f, nil
}

func (f *File) Matches(docsRoot, outputPath, provider, model, detail string) bool {
	if f == nil {
		return false
	}
	return f.DocsRoot == docsRoot &&
		f.OutputPath == outputPath &&
		f.Provider == provider &&
		f.Model == model &&
		f.Detail == detail
}

func (f *File) SaveAtomic(path string) error {
	if f == nil {
		return nil
	}
	parent := filepath.Dir(path)
	if st, err := os.Stat(parent); err != nil || !st.IsDir() {
		if err == nil {
			err = fmt.Errorf("%s is not a directory", parent)
		}
		return fmt.Errorf("progress parent directory invalid: %w", err)
	}
	f.Version = Version
	f.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal progress: %w", err)
	}
	return fileutil.WriteFileAtomic(path, data, 0o600)
}
