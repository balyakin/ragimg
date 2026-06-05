package hashutil

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"

	"github.com/balyakin/ragimg/internal/parser"
)

const PromptVersion = "ragimg-default-v1"

func SHA256HexBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func SHA256HexString(s string) string {
	return SHA256HexBytes([]byte(s))
}

func FileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return SHA256HexBytes(data), nil
}

func CanonicalRemoteURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("unsupported remote URL scheme %q", u.Scheme)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = canonicalHost(u)
	u.Fragment = ""
	return u.String(), nil
}

func canonicalHost(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port == "" || (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80") {
		if strings.Contains(host, ":") {
			return "[" + host + "]"
		}
		return host
	}
	return net.JoinHostPort(host, port)
}

func ContextHash(ref parser.ImageRef) (string, error) {
	headingPath := ref.HeadingPath
	if headingPath == nil {
		headingPath = []string{}
	}
	payload := map[string]any{
		"alt_text":        ref.AltText,
		"heading_path":    headingPath,
		"section_heading": ref.SectionHeading,
		"context_before":  ref.ContextBefore,
		"context_after":   ref.ContextAfter,
		"prompt_version":  PromptVersion,
	}
	return canonicalHash(payload)
}

func CacheKey(imageHash, contextHash, provider, model, detail string) (string, error) {
	payload := map[string]any{
		"image_hash":   imageHash,
		"context_hash": contextHash,
		"provider":     provider,
		"model":        model,
		"detail":       detail,
	}
	return canonicalHash(payload)
}

func ChunkID(sourceFile, originalPath string, referenceIndex int, cacheKey string) (string, error) {
	payload := map[string]any{
		"source_file":     sourceFile,
		"original_path":   originalPath,
		"reference_index": referenceIndex,
		"cache_key":       cacheKey,
	}
	h, err := canonicalHash(payload)
	if err != nil {
		return "", err
	}
	return "img_" + h[:16], nil
}

func canonicalHash(v any) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return SHA256HexBytes(data), nil
}
