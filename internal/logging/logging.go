package logging

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

type Logger struct {
	mu     sync.Mutex
	out    io.Writer
	file   *os.File
	format string
}

func New(path, format string) (*Logger, error) {
	if path == "" {
		return &Logger{out: io.Discard, format: format}, nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &Logger{out: f, file: f, format: format}, nil
}

func (l *Logger) Close() error {
	if l == nil || l.file == nil {
		return nil
	}
	return l.file.Close()
}

func (l *Logger) Info(stage, msg string, fields map[string]any) {
	l.write("info", stage, msg, fields)
}

func (l *Logger) Warn(stage, msg string, fields map[string]any) {
	l.write("warn", stage, msg, fields)
}

func (l *Logger) Error(stage, msg string, fields map[string]any) {
	l.write("error", stage, msg, fields)
}

func (l *Logger) write(level, stage, msg string, fields map[string]any) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	msg = Redact(msg)
	if l.format == "json" {
		record := map[string]any{
			"ts":    time.Now().UTC().Format(time.RFC3339),
			"level": level,
			"msg":   msg,
			"stage": stage,
		}
		for k, v := range fields {
			record[k] = redactAny(v)
		}
		data, _ := json.Marshal(record)
		_, _ = fmt.Fprintln(l.out, string(data))
		return
	}
	if stage != "" {
		_, _ = fmt.Fprintf(l.out, "%s %-5s [%s] %s\n", time.Now().UTC().Format(time.RFC3339), level, stage, msg)
	} else {
		_, _ = fmt.Fprintf(l.out, "%s %-5s %s\n", time.Now().UTC().Format(time.RFC3339), level, msg)
	}
}

func Redact(s string) string {
	lower := strings.ToLower(s)
	if strings.Contains(lower, "authorization:") || strings.Contains(lower, "api_key") || strings.Contains(lower, "api-key") {
		return "[redacted]"
	}
	if strings.HasPrefix(s, "sk-") && len(s) > 20 {
		return "[redacted]"
	}
	return s
}

func redactAny(v any) any {
	switch x := v.(type) {
	case string:
		return Redact(x)
	case []string:
		out := make([]string, len(x))
		for i := range x {
			out[i] = Redact(x[i])
		}
		return out
	default:
		return v
	}
}
