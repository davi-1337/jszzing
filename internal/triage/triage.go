package triage

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/davi-1337/jszzing/internal/coverage"
	"github.com/davi-1337/jszzing/internal/executor"
)

type Store struct {
	dir  string
	seen map[string]bool
}

type Crash struct {
	ID        string           `json:"id"`
	Outcome   executor.Outcome `json:"outcome"`
	Status    int              `json:"status"`
	Signal    syscall.Signal   `json:"signal"`
	HitEdges  int              `json:"hit_edges"`
	NewEdges  []uint32         `json:"new_edges"`
	Duration  time.Duration    `json:"duration"`
	Source    string           `json:"source"`
	Stderr    string           `json:"stderr"`
	CreatedAt time.Time        `json:"created_at"`
}

func New(dir string) (*Store, error) {
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	return &Store{dir: dir, seen: map[string]bool{}}, nil
}

func (s *Store) Save(source string, execResult executor.Result, covResult coverage.Result) (*Crash, bool, error) {
	id := signature(execResult, covResult)
	if s.seen[id] {
		return nil, false, nil
	}
	s.seen[id] = true
	crash := &Crash{
		ID:        id,
		Outcome:   execResult.Outcome,
		Status:    execResult.Status,
		Signal:    execResult.Signal,
		HitEdges:  covResult.HitEdges,
		NewEdges:  append([]uint32(nil), covResult.NewEdges...),
		Duration:  execResult.Duration,
		CreatedAt: time.Now().UTC(),
		Stderr:    trimForMetadata(execResult.Stderr),
	}
	if s.dir == "" {
		return crash, true, nil
	}
	sourcePath := filepath.Join(s.dir, id+".js")
	metaPath := filepath.Join(s.dir, id+".json")
	if err := os.WriteFile(sourcePath, []byte(source), 0o600); err != nil {
		return nil, false, err
	}
	crash.Source = sourcePath
	data, err := json.MarshalIndent(crash, "", "  ")
	if err != nil {
		return nil, false, err
	}
	if err := os.WriteFile(metaPath, append(data, '\n'), 0o600); err != nil {
		return nil, false, err
	}
	return crash, true, nil
}

func MinimizeLines(source string, predicate func(string) bool) string {
	lines := strings.Split(source, "\n")
	changed := true
	for changed {
		changed = false
		for i := 0; i < len(lines); i++ {
			candidateLines := append([]string{}, lines[:i]...)
			candidateLines = append(candidateLines, lines[i+1:]...)
			candidate := strings.Join(candidateLines, "\n")
			if strings.TrimSpace(candidate) == "" {
				continue
			}
			if predicate(candidate) {
				lines = candidateLines
				changed = true
				break
			}
		}
	}
	return strings.Join(lines, "\n")
}

func signature(execResult executor.Result, covResult coverage.Result) string {
	h := sha1.New()
	_, _ = fmt.Fprintf(h, "%s:%d:%d:", execResult.Outcome, execResult.Status, execResult.Signal)
	_, _ = h.Write([]byte(firstMeaningfulLine(execResult.Stderr)))
	for _, edge := range covResult.NewEdges {
		_, _ = fmt.Fprintf(h, ":%d", edge)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func firstMeaningfulLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return ""
}

func trimForMetadata(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 4096 {
		return s[:4096]
	}
	return s
}
