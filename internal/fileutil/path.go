package fileutil

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

var DefaultIgnoredDirs = []string{".git", "node_modules", "vendor", "dist", "build", ".next", ".docusaurus", ".vitepress/cache"}

func AbsClean(path string) (string, error) {
	if path == "" {
		path = "."
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

func RelDisplay(root, path string) string {
	if path == "" {
		return ""
	}
	if IsRemote(path) {
		return path
	}
	rel, err := filepath.Rel(root, path)
	if err == nil && rel != "." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".." {
		return filepath.ToSlash(rel)
	}
	return filepath.Clean(path)
}

func IsRemote(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func StripLocalQueryFragment(raw string) string {
	cut := len(raw)
	for _, sep := range []string{"?", "#"} {
		if i := strings.Index(raw, sep); i >= 0 && i < cut {
			cut = i
		}
	}
	return raw[:cut]
}

func ResolveLocalRef(docFile, raw string) (string, error) {
	cleanRaw := StripLocalQueryFragment(raw)
	if cleanRaw == "" {
		return "", fmt.Errorf("empty local image path")
	}
	if filepath.IsAbs(cleanRaw) {
		return filepath.Clean(cleanRaw), nil
	}
	return filepath.Clean(filepath.Join(filepath.Dir(docFile), cleanRaw)), nil
}

func SymlinkTargetWithin(root, path string) (bool, string, error) {
	cleanPath := filepath.Clean(path)
	resolved, err := filepath.EvalSymlinks(cleanPath)
	if err != nil {
		return false, "", err
	}
	resolved = filepath.Clean(resolved)

	cleanRoot := filepath.Clean(root)
	insideRoot, err := pathWithin(cleanRoot, cleanPath)
	if err != nil {
		return false, resolved, err
	}
	if !insideRoot {
		if cleanPath == resolved {
			return true, resolved, nil
		}
		info, err := os.Lstat(cleanPath)
		if err != nil {
			return false, "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return true, resolved, nil
		}
	}

	if cleanPath == resolved {
		return true, resolved, nil
	}

	resolvedRoot, err := filepath.EvalSymlinks(cleanRoot)
	if err != nil {
		resolvedRoot = cleanRoot
	} else {
		resolvedRoot = filepath.Clean(resolvedRoot)
	}
	insideResolvedRoot, err := pathWithin(resolvedRoot, resolved)
	return insideResolvedRoot, resolved, err
}

func pathWithin(root, path string) (bool, error) {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false, err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false, nil
	}
	return true, nil
}

func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	tempPath := path + ".tmp"
	file, err := os.OpenFile(tempPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, perm)
	if err != nil {
		return fmt.Errorf("open temp file: %w", err)
	}
	removeTemp := true
	defer func() {
		if removeTemp {
			_ = os.Remove(tempPath)
		}
	}()

	written, err := file.Write(data)
	if err != nil {
		_ = file.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if written != len(data) {
		_ = file.Close()
		return fmt.Errorf("write temp file: %w", io.ErrShortWrite)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("rename temp file: %w", err)
	}
	removeTemp = false
	return nil
}

func EnsureDir(path string) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return errors.New("not a directory")
	}
	return nil
}

func IsIgnoredRel(rel string) bool {
	rel = filepath.ToSlash(filepath.Clean(rel))
	parts := strings.Split(rel, "/")
	for _, ignored := range DefaultIgnoredDirs {
		ignored = filepath.ToSlash(filepath.Clean(ignored))
		ignoredParts := strings.Split(ignored, "/")
		if len(ignoredParts) == 1 {
			for _, p := range parts {
				if p == ignored {
					return true
				}
			}
			continue
		}
		for i := 0; i+len(ignoredParts) <= len(parts); i++ {
			match := true
			for j := range ignoredParts {
				if parts[i+j] != ignoredParts[j] {
					match = false
					break
				}
			}
			if match {
				return true
			}
		}
	}
	return false
}
