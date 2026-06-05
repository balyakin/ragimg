package parser

import "strings"

type ImageRef struct {
	SourceFile     string
	SourceType     string
	ImagePath      string
	OriginalPath   string
	AltText        string
	Title          string
	SectionHeading string
	HeadingPath    []string
	ContextBefore  string
	ContextAfter   string
	IsRemote       bool
	ReferenceIndex int
}

func NormalizeContext(text string) string {
	fields := strings.Fields(text)
	return strings.Join(fields, " ")
}
