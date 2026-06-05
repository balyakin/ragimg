package cache

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/balyakin/ragimg/internal/buildinfo"
	"github.com/balyakin/ragimg/internal/fileutil"
)

const Version = 1

type File struct {
	Version   int              `json:"version"`
	Tool      string           `json:"tool"`
	Entries   map[string]Entry `json:"entries"`
	UpdatedAt string           `json:"updated_at"`
}

type Entry struct {
	CacheKey      string `json:"cache_key"`
	ImageHash     string `json:"image_hash"`
	ContextHash   string `json:"context_hash"`
	SourceFile    string `json:"source_file"`
	ImagePath     string `json:"image_path"`
	Provider      string `json:"provider"`
	Model         string `json:"model"`
	Detail        string `json:"detail"`
	PromptVersion string `json:"prompt_version"`
	Caption       string `json:"caption"`
	Tokens        int    `json:"tokens"`
	CreatedAt     string `json:"created_at"`
}

func New() *File {
	return &File{
		Version: Version,
		Tool:    buildinfo.ToolName,
		Entries: map[string]Entry{},
	}
}

func Load(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return New(), nil
		}
		return nil, fmt.Errorf("read cache: %w", err)
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse cache: %w", err)
	}
	if f.Version > Version {
		return nil, fmt.Errorf("cache version %d is newer than supported version %d", f.Version, Version)
	}
	if f.Version == 0 {
		f.Version = Version
	}
	if f.Tool == "" {
		f.Tool = buildinfo.ToolName
	}
	if f.Entries == nil {
		f.Entries = map[string]Entry{}
	}
	return &f, nil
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
		return fmt.Errorf("cache parent directory invalid: %w", err)
	}
	f.Version = Version
	f.Tool = buildinfo.ToolName
	f.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal cache: %w", err)
	}
	return fileutil.WriteFileAtomic(path, data, 0o600)
}
