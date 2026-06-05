package output

import (
	"bufio"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	FormatJSONL = "jsonl"
	FormatJSON  = "json"
	FormatCSV   = "csv"
	FormatMD    = "md"
)

type Writer struct {
	format     string
	path       string
	stdout     bool
	file       *os.File
	buf        *bufio.Writer
	writer     io.Writer
	csv        *csv.Writer
	chunks     []Chunk
	wroteFirst bool
	sha        hash.Hash
	mw         io.Writer
}

func NewWriter(format, path string, stdout io.Writer) (*Writer, error) {
	if !ValidFormat(format) {
		return nil, fmt.Errorf("unknown output format %q", format)
	}
	w := &Writer{format: format, path: path}
	h := sha256.New()
	w.sha = h
	if path == "-" {
		w.stdout = true
		w.mw = io.MultiWriter(stdout, w.sha)
		w.writer = w.mw
		w.buf = bufio.NewWriter(w.writer)
		if format == FormatCSV {
			w.csv = csv.NewWriter(w.buf)
			if err := w.csv.Write(csvHeader()); err != nil {
				return nil, err
			}
		}
		return w, nil
	}
	parent := filepath.Dir(path)
	if st, err := os.Stat(parent); err != nil || !st.IsDir() {
		if err == nil {
			err = fmt.Errorf("%s is not a directory", parent)
		}
		return nil, fmt.Errorf("output parent directory invalid: %w", err)
	}
	partial := path + ".partial"
	f, err := os.OpenFile(partial, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("create partial output: %w", err)
	}
	w.file = f
	w.mw = io.MultiWriter(f, w.sha)
	w.writer = w.mw
	w.buf = bufio.NewWriter(w.writer)
	if format == FormatCSV {
		w.csv = csv.NewWriter(w.buf)
		if err := w.csv.Write(csvHeader()); err != nil {
			return nil, err
		}
	}
	return w, nil
}

func ValidFormat(v string) bool {
	switch v {
	case FormatJSONL, FormatJSON, FormatCSV, FormatMD:
		return true
	default:
		return false
	}
}

func (w *Writer) WriteChunk(chunk Chunk) error {
	switch w.format {
	case FormatJSONL:
		data, err := json.Marshal(chunk)
		if err != nil {
			return err
		}
		if _, err := w.buf.Write(data); err != nil {
			return err
		}
		if err := w.buf.WriteByte('\n'); err != nil {
			return err
		}
	case FormatJSON:
		w.chunks = append(w.chunks, chunk)
	case FormatCSV:
		if err := w.csv.Write(csvRow(chunk)); err != nil {
			return err
		}
	case FormatMD:
		if _, err := fmt.Fprintf(w.buf, "## %s\n\n", chunk.ID); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w.buf, "**Image:** `%s`\n\n", chunk.Metadata.ImagePath); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w.buf, "**Source:** `%s`\n\n", chunk.Metadata.SourceFile); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w.buf, "%s\n\n", chunk.Text); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w.buf, "| Key | Value |\n| --- | --- |\n"); err != nil {
			return err
		}
		rows := [][2]string{
			{"provider", chunk.Metadata.Provider},
			{"model", chunk.Metadata.Model},
			{"detail", chunk.Metadata.Detail},
			{"cache_key", chunk.Metadata.CacheKey},
			{"cached", fmt.Sprintf("%t", chunk.Metadata.Cached)},
		}
		for _, row := range rows {
			if _, err := fmt.Fprintf(w.buf, "| %s | `%s` |\n", escapeMDTable(row[0]), escapeMDTable(row[1])); err != nil {
				return err
			}
		}
		if _, err := w.buf.WriteString("\n"); err != nil {
			return err
		}
	}
	if w.format == FormatJSONL || w.format == FormatCSV || w.format == FormatMD {
		return w.buf.Flush()
	}
	return nil
}

func (w *Writer) CloseSuccess() (string, error) {
	if w.format == FormatJSON {
		data, err := json.MarshalIndent(w.chunks, "", "  ")
		if err != nil {
			return "", err
		}
		if _, err := w.buf.Write(data); err != nil {
			return "", err
		}
		if err := w.buf.WriteByte('\n'); err != nil {
			return "", err
		}
	}
	if w.csv != nil {
		w.csv.Flush()
		if err := w.csv.Error(); err != nil {
			return "", err
		}
	}
	if err := w.buf.Flush(); err != nil {
		return "", err
	}
	if w.file != nil {
		if err := w.file.Sync(); err != nil {
			w.file.Close()
			return "", err
		}
		if err := w.file.Close(); err != nil {
			return "", err
		}
		if err := os.Rename(w.path+".partial", w.path); err != nil {
			return "", err
		}
	}
	sum := w.sha.Sum(nil)
	return hex.EncodeToString(sum), nil
}

func (w *Writer) CloseAbort() error {
	if w == nil {
		return nil
	}
	if w.csv != nil {
		w.csv.Flush()
	}
	if w.buf != nil {
		_ = w.buf.Flush()
	}
	if w.file != nil {
		err := w.file.Close()
		if !w.stdout && w.path != "" {
			if removeErr := os.Remove(w.path + ".partial"); err == nil && removeErr != nil && !os.IsNotExist(removeErr) {
				err = removeErr
			}
		}
		return err
	}
	return nil
}

func csvHeader() []string {
	return []string{"id", "text", "source_file", "source_type", "image_path", "original_path", "is_remote", "alt_text", "title", "section_heading", "heading_path", "provider", "model", "detail", "image_hash", "cache_key", "cached", "indexed_at"}
}

func csvRow(c Chunk) []string {
	m := c.Metadata
	return []string{
		c.ID, c.Text, m.SourceFile, m.SourceType, m.ImagePath, m.OriginalPath, fmt.Sprintf("%t", m.IsRemote),
		m.AltText, m.Title, m.SectionHeading, strings.Join(m.HeadingPath, " > "), m.Provider, m.Model, m.Detail,
		m.ImageHash, m.CacheKey, fmt.Sprintf("%t", m.Cached), m.IndexedAt,
	}
}

func escapeMDTable(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, "|", `\|`)
}
