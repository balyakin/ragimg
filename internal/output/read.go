package output

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"strings"
)

func ReadChunks(path string, stdin io.Reader) ([]Chunk, error) {
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return nil, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var chunks []Chunk
		if err := json.Unmarshal([]byte(trimmed), &chunks); err != nil {
			return nil, err
		}
		return chunks, nil
	}
	sc := bufio.NewScanner(strings.NewReader(trimmed))
	sc.Buffer(make([]byte, 1024), 16*1024*1024)
	var chunks []Chunk
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var c Chunk
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			return nil, err
		}
		chunks = append(chunks, c)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return chunks, nil
}
