package filter

import "github.com/balyakin/ragimg/internal/parser"

const (
	ActionQueued   = "queued"
	ActionSkipped  = "skipped"
	ActionCacheHit = "cache_hit"
	ActionDedupHit = "dedup_hit"
)

type Result struct {
	Ref       parser.ImageRef
	Action    string
	Reason    string
	ImageHash string
	Width     int
	Height    int
	FileSize  int64
}
