package filter

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/balyakin/ragimg/internal/fileutil"
	"github.com/balyakin/ragimg/internal/hashutil"
	"github.com/balyakin/ragimg/internal/parser"
	_ "golang.org/x/image/webp"
)

const (
	MinBytes       = 1024
	MaxBytes       = 20 * 1024 * 1024
	MinWidth       = 100
	MinHeight      = 100
	MinAspectRatio = 0.1
	MaxAspectRatio = 10.0
)

var JunkTokens = []string{"logo", "icon", "avatar", "badge", "banner", "separator", "divider", "spacer", "pixel", "tracking", "favicon", "social", "share", "button"}

func Analyze(ref parser.ImageRef, docsRoot string, allowHosts []string) Result {
	res := Result{Ref: ref, Action: ActionQueued}
	if ref.IsRemote {
		return analyzeRemote(res, allowHosts)
	}
	return analyzeLocal(res, docsRoot)
}

func analyzeRemote(res Result, allowHosts []string) Result {
	u, err := url.Parse(res.Ref.ImagePath)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return skip(res, "remote URL with unsupported scheme")
	}
	if len(allowHosts) > 0 {
		allowed := false
		host := strings.ToLower(u.Hostname())
		for _, h := range allowHosts {
			if strings.ToLower(h) == host {
				allowed = true
				break
			}
		}
		if !allowed {
			return skip(res, "remote URL blocked by allow-hosts")
		}
	}
	if junkFilename(u.Path) {
		return skip(res, "junk filename: "+matchedJunkToken(u.Path))
	}
	if visibleExtension(u.Path) && !parser.IsSupportedImage(u.Path) {
		return skip(res, "remote URL with unsupported extension")
	}
	canonical, err := hashutil.CanonicalRemoteURL(res.Ref.ImagePath)
	if err != nil {
		return skip(res, "remote URL with unsupported scheme")
	}
	res.ImageHash = hashutil.SHA256HexString(canonical)
	return res
}

func analyzeLocal(res Result, docsRoot string) Result {
	path := res.Ref.ImagePath
	within, _, err := fileutil.SymlinkTargetWithin(docsRoot, path)
	if err != nil {
		return skip(res, "local file missing")
	}
	if !within {
		return skip(res, "symlink outside docs root")
	}
	info, err := os.Stat(path)
	if err != nil {
		return skip(res, "local file missing")
	}
	ext := strings.ToLower(filepath.Ext(fileutil.StripLocalQueryFragment(path)))
	if !parser.IsSupportedImage(path) {
		return skip(res, "unsupported format")
	}
	res.FileSize = info.Size()
	if res.FileSize < MinBytes {
		return skip(res, "file size below 1024 bytes")
	}
	if res.FileSize > MaxBytes {
		return skip(res, "file size above 20 MB")
	}
	width, height, err := dimensions(path, ext)
	if err != nil || width <= 0 || height <= 0 {
		return skip(res, "missing or unreadable image dimensions")
	}
	res.Width = width
	res.Height = height
	if width < MinWidth {
		return skip(res, "width below 100 pixels")
	}
	if height < MinHeight {
		return skip(res, "height below 100 pixels")
	}
	ratio := float64(width) / float64(height)
	if ratio < MinAspectRatio || ratio > MaxAspectRatio || math.IsNaN(ratio) || math.IsInf(ratio, 0) {
		return skip(res, "aspect ratio below 0.1 or above 10.0")
	}
	if junkFilename(path) {
		return skip(res, "junk filename: "+matchedJunkToken(path))
	}
	if isGitLFSPointer(path) {
		return skip(res, "Git LFS pointer file")
	}
	h, err := hashutil.FileSHA256(path)
	if err != nil {
		return skip(res, "local file missing")
	}
	res.ImageHash = h
	return res
}

func skip(res Result, reason string) Result {
	res.Action = ActionSkipped
	res.Reason = reason
	return res
}

func dimensions(path, ext string) (int, int, error) {
	if ext == ".svg" {
		return svgDimensions(path)
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0, err
	}
	return cfg.Width, cfg.Height, nil
}

type svgRoot struct {
	XMLName xml.Name `xml:"svg"`
	Width   string   `xml:"width,attr"`
	Height  string   `xml:"height,attr"`
	ViewBox string   `xml:"viewBox,attr"`
}

func svgDimensions(path string) (int, int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, err
	}
	var root svgRoot
	if err := xml.Unmarshal(data, &root); err != nil {
		return 0, 0, err
	}
	w := parseSVGLength(root.Width)
	h := parseSVGLength(root.Height)
	if w > 0 && h > 0 {
		return w, h, nil
	}
	fields := strings.Fields(strings.ReplaceAll(root.ViewBox, ",", " "))
	if len(fields) == 4 {
		vw, _ := strconv.ParseFloat(fields[2], 64)
		vh, _ := strconv.ParseFloat(fields[3], 64)
		return int(math.Round(vw)), int(math.Round(vh)), nil
	}
	return 0, 0, fmt.Errorf("missing svg dimensions")
}

func parseSVGLength(raw string) int {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimSuffix(raw, "px")
	raw = strings.TrimRight(raw, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ%")
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0
	}
	return int(math.Round(v))
}

func visibleExtension(path string) bool {
	ext := filepath.Ext(path)
	return ext != ""
}

func junkFilename(path string) bool {
	return matchedJunkToken(path) != ""
}

func matchedJunkToken(path string) string {
	name := strings.ToLower(filepath.Base(fileutil.StripLocalQueryFragment(path)))
	name = strings.TrimSuffix(name, filepath.Ext(name))
	for _, token := range JunkTokens {
		if strings.Contains(name, token) {
			return token
		}
	}
	return ""
}

func isGitLFSPointer(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	limited, err := io.ReadAll(io.LimitReader(f, 512))
	if err != nil {
		return false
	}
	return bytes.HasPrefix(limited, []byte("version https://git-lfs.github.com/spec/v1"))
}
