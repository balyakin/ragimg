package run

import (
	"io"
)

const (
	ExitSuccess       = 0
	ExitUserError     = 1
	ExitProviderError = 2
	ExitInterrupted   = 3
	ExitInternalError = 4
)

type IO struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

type Summary struct {
	ScannedFiles  int64
	ImagesFound   int64
	Skipped       int64
	CacheHits     int64
	DedupHits     int64
	Processed     int64
	WrittenChunks int64
	Errors        int64
	Tokens        int64
	Output        string
	Cache         string
}
