package run

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/balyakin/ragimg/internal/fileutil"
	"github.com/balyakin/ragimg/internal/parser"
	"github.com/gobwas/glob"
)

type globSet struct {
	patterns []string
	globs    []glob.Glob
}

type scanPlan struct {
	docIncludes globSet
	imgIncludes globSet
	excludes    globSet
}

func buildScanPlan(include, exclude []string) (scanPlan, error) {
	var plan scanPlan
	for _, p := range include {
		if isDocPattern(p) {
			g, err := compileGlob(p)
			if err != nil {
				return plan, err
			}
			plan.docIncludes.add(p, g)
		}
		if isImagePattern(p) {
			g, err := compileGlob(p)
			if err != nil {
				return plan, err
			}
			plan.imgIncludes.add(p, g)
		}
	}
	for _, p := range exclude {
		g, err := compileGlob(p)
		if err != nil {
			return plan, err
		}
		plan.excludes.add(p, g)
	}
	return plan, nil
}

func scanDocuments(root string, include, exclude []string) ([]string, error) {
	plan, err := buildScanPlan(include, exclude)
	if err != nil {
		return nil, err
	}
	var files []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		rel := relSlash(root, path)
		if d.IsDir() {
			if fileutil.IsIgnoredRel(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if !parser.IsSupportedDoc(path) {
			return nil
		}
		if plan.excludes.matchAny(rel, filepath.ToSlash(path)) {
			return nil
		}
		if len(plan.docIncludes.globs) > 0 && !plan.docIncludes.matchAny(rel, filepath.ToSlash(path)) {
			return nil
		}
		files = append(files, path)
		return nil
	})
	return files, err
}

func imageGlobAllowed(root string, refPath string, include, exclude []string) (bool, string, error) {
	plan, err := buildScanPlan(include, exclude)
	if err != nil {
		return false, "", err
	}
	allowed, reason := imageAllowedByPlan(root, refPath, plan)
	return allowed, reason, nil
}

func imageAllowedByPlan(root string, refPath string, plan scanPlan) (bool, string) {
	candidates := []string{filepath.ToSlash(refPath)}
	if !strings.HasPrefix(refPath, "http://") && !strings.HasPrefix(refPath, "https://") {
		rel := relSlash(root, refPath)
		if fileutil.IsIgnoredRel(rel) {
			return false, "excluded by default ignored directory"
		}
		candidates = append(candidates, rel)
	}
	if plan.excludes.matchAny(candidates...) {
		return false, "excluded by glob"
	}
	if len(plan.imgIncludes.globs) > 0 && !plan.imgIncludes.matchAny(candidates...) {
		return false, "not included by glob"
	}
	return true, ""
}

func (s *globSet) add(pattern string, g glob.Glob) {
	s.patterns = append(s.patterns, pattern)
	s.globs = append(s.globs, g)
}

func (s globSet) matchAny(values ...string) bool {
	for _, value := range values {
		value = filepath.ToSlash(value)
		for _, g := range s.globs {
			if g.Match(value) {
				return true
			}
		}
	}
	return false
}

func compileGlob(pattern string) (glob.Glob, error) {
	g, err := glob.Compile(filepath.ToSlash(pattern), '/')
	if err != nil {
		return nil, fmt.Errorf("invalid glob %q: %w", pattern, err)
	}
	return g, nil
}

func isDocPattern(pattern string) bool {
	p := strings.ToLower(pattern)
	for _, ext := range []string{".md", ".mdx", ".html", ".htm"} {
		if strings.Contains(p, ext) {
			return true
		}
	}
	return false
}

func isImagePattern(pattern string) bool {
	p := strings.ToLower(pattern)
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg"} {
		if strings.Contains(p, ext) {
			return true
		}
	}
	return false
}

func relSlash(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}
