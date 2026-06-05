package output

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestWriterCloseAbortRemovesPartialFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chunks.jsonl")
	w, err := NewWriter(FormatJSONL, path, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.WriteChunk(Chunk{ID: "img_1", Text: "caption", Metadata: Metadata{ChunkType: "image_caption"}}); err != nil {
		t.Fatal(err)
	}
	if err := w.CloseAbort(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".partial"); !os.IsNotExist(err) {
		t.Fatalf("partial file still exists or stat failed unexpectedly: %v", err)
	}
}
