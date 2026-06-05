package run

import (
	"os"
	"path/filepath"

	"github.com/balyakin/ragimg/internal/config"
	"github.com/balyakin/ragimg/internal/output"
	reportgen "github.com/balyakin/ragimg/internal/report"
)

func Report(cfg config.Report, ioStreams IO) (int, error) {
	if ioStreams.Stdout == nil {
		ioStreams.Stdout = os.Stdout
	}
	if ioStreams.Stderr == nil {
		ioStreams.Stderr = os.Stderr
	}
	if ioStreams.Stdin == nil {
		ioStreams.Stdin = os.Stdin
	}
	chunks, err := output.ReadChunks(cfg.Input, ioStreams.Stdin)
	if err != nil {
		return ExitUserError, err
	}
	docsRoot := reportgen.DefaultDocsRoot(cfg.Input, cfg.DocsRoot, ioStreams.Stderr)
	reportOutput := cfg.Output
	if reportOutput != "-" {
		if abs, err := filepath.Abs(reportOutput); err == nil {
			reportOutput = filepath.Clean(abs)
		}
	}
	res, err := reportgen.Generate(chunks, reportgen.Options{
		OutputPath:    reportOutput,
		DocsRoot:      docsRoot,
		MaxEmbedBytes: cfg.MaxEmbedBytes,
		NoEmbedImages: cfg.NoEmbedImages,
		WarningWriter: ioStreams.Stderr,
	})
	if err != nil {
		return ExitInternalError, err
	}
	if err := reportgen.Write(cfg.Output, res.HTML, ioStreams.Stdout); err != nil {
		return ExitUserError, err
	}
	if !cfg.Quiet && cfg.Output != "-" {
		_, _ = ioStreams.Stderr.Write([]byte("Report: " + cfg.Output + "\n"))
	}
	return ExitSuccess, nil
}
