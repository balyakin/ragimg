package hashutil

import (
	"testing"

	"github.com/balyakin/ragimg/internal/parser"
)

func TestCanonicalRemoteURLHashInputs(t *testing.T) {
	got, err := CanonicalRemoteURL("HTTPS://Example.COM:443/a/b.png?x=1#frag")
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://example.com/a/b.png?x=1" {
		t.Fatalf("unexpected canonical URL: %s", got)
	}
	got, err = CanonicalRemoteURL("http://Example.COM:8080/a.png#frag")
	if err != nil {
		t.Fatal(err)
	}
	if got != "http://example.com:8080/a.png" {
		t.Fatalf("unexpected non-default port canonical URL: %s", got)
	}
}

func TestCacheKeyChangesWithContext(t *testing.T) {
	ref := parser.ImageRef{AltText: "A", SectionHeading: "S", HeadingPath: []string{"S"}, ContextBefore: "before", ContextAfter: "after"}
	h1, err := ContextHash(ref)
	if err != nil {
		t.Fatal(err)
	}
	ref.ContextAfter = "different"
	h2, err := ContextHash(ref)
	if err != nil {
		t.Fatal(err)
	}
	if h1 == h2 {
		t.Fatal("context hash did not change")
	}
	k1, err := CacheKey("image", h1, "openai", "gpt-5.4-mini", "low")
	if err != nil {
		t.Fatal(err)
	}
	k2, err := CacheKey("image", h1, "openai", "gpt-5.5", "low")
	if err != nil {
		t.Fatal(err)
	}
	if k1 == k2 {
		t.Fatal("cache key did not change with model")
	}
}

func TestContextHashTreatsNilAndEmptyHeadingPathEqually(t *testing.T) {
	nilHash, err := ContextHash(parser.ImageRef{AltText: "Diagram"})
	if err != nil {
		t.Fatal(err)
	}
	emptyHash, err := ContextHash(parser.ImageRef{AltText: "Diagram", HeadingPath: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if nilHash != emptyHash {
		t.Fatalf("nil and empty heading path hashes differ: %s != %s", nilHash, emptyHash)
	}
}
