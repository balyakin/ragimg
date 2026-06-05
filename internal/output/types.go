package output

type Chunk struct {
	ID       string   `json:"id"`
	Text     string   `json:"text"`
	Metadata Metadata `json:"metadata"`
}

type Metadata struct {
	ChunkType      string   `json:"chunk_type"`
	SourceFile     string   `json:"source_file"`
	SourceType     string   `json:"source_type"`
	ImagePath      string   `json:"image_path"`
	OriginalPath   string   `json:"original_path"`
	IsRemote       bool     `json:"is_remote"`
	AltText        string   `json:"alt_text,omitempty"`
	Title          string   `json:"title,omitempty"`
	SectionHeading string   `json:"section_heading,omitempty"`
	HeadingPath    []string `json:"heading_path,omitempty"`
	ContextBefore  string   `json:"context_before,omitempty"`
	ContextAfter   string   `json:"context_after,omitempty"`
	Provider       string   `json:"provider"`
	Model          string   `json:"model"`
	Detail         string   `json:"detail"`
	ImageHash      string   `json:"image_hash"`
	CacheKey       string   `json:"cache_key"`
	Cached         bool     `json:"cached"`
	IndexedAt      string   `json:"indexed_at"`
}
