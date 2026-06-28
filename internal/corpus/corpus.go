package corpus

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"time"

	"github.com/davi-1337/jszzing/internal/coverage"
)

type Entry struct {
	ID         string        `json:"id"`
	Path       string        `json:"path"`
	Source     string        `json:"-"`
	NewEdges   []uint32      `json:"new_edges"`
	HitEdges   int           `json:"hit_edges"`
	Duration   time.Duration `json:"duration"`
	Executions uint64        `json:"executions"`
	CreatedAt  time.Time     `json:"created_at"`
}

type Corpus struct {
	dir      string
	rng      *rand.Rand
	entries  []*Entry
	edgeFreq map[uint32]uint64
}

func New(dir string, seed int64) (*Corpus, error) {
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	return &Corpus{
		dir:      dir,
		rng:      rand.New(rand.NewSource(seed)),
		edgeFreq: map[uint32]uint64{},
	}, nil
}

func (c *Corpus) Len() int {
	return len(c.entries)
}

func (c *Corpus) Entries() []*Entry {
	out := make([]*Entry, len(c.entries))
	copy(out, c.entries)
	return out
}

func (c *Corpus) Add(source string, cov coverage.Result, duration time.Duration) (*Entry, bool, error) {
	if source == "" {
		return nil, false, errors.New("source is empty")
	}
	if len(c.entries) > 0 && len(cov.NewEdges) == 0 {
		return nil, false, nil
	}
	id := entryID(source, cov.NewEdges)
	for _, entry := range c.entries {
		if entry.ID == id {
			return entry, false, nil
		}
	}
	entry := &Entry{
		ID:        id,
		Source:    source,
		NewEdges:  append([]uint32(nil), cov.NewEdges...),
		HitEdges:  cov.HitEdges,
		Duration:  duration,
		CreatedAt: time.Now().UTC(),
	}
	for _, edge := range cov.NewEdges {
		c.edgeFreq[edge]++
	}
	if c.dir != "" {
		if err := c.persist(entry); err != nil {
			return nil, false, err
		}
	}
	c.entries = append(c.entries, entry)
	return entry, true, nil
}

func (c *Corpus) Pick() *Entry {
	if len(c.entries) == 0 {
		return nil
	}
	total := 0.0
	weights := make([]float64, len(c.entries))
	for i, entry := range c.entries {
		weight := c.energy(entry)
		weights[i] = weight
		total += weight
	}
	pick := c.rng.Float64() * total
	for i, weight := range weights {
		pick -= weight
		if pick <= 0 {
			c.entries[i].Executions++
			return c.entries[i]
		}
	}
	last := c.entries[len(c.entries)-1]
	last.Executions++
	return last
}

func (c *Corpus) energy(entry *Entry) float64 {
	rarity := 1.0
	for _, edge := range entry.NewEdges {
		rarity += 1.0 / math.Sqrt(float64(c.edgeFreq[edge]+1))
	}
	speed := 1.0
	if entry.Duration > 0 {
		speed = 1000.0 / math.Max(1.0, float64(entry.Duration.Microseconds()))
	}
	freshness := 1.0 / math.Sqrt(float64(entry.Executions+1))
	return (1.0 + float64(len(entry.NewEdges))*2.0 + rarity) * speed * freshness
}

func (c *Corpus) persist(entry *Entry) error {
	sourcePath := filepath.Join(c.dir, entry.ID+".js")
	metaPath := filepath.Join(c.dir, entry.ID+".json")
	if err := os.WriteFile(sourcePath, []byte(entry.Source), 0o600); err != nil {
		return err
	}
	entry.Path = sourcePath
	meta, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(metaPath, append(meta, '\n'), 0o600)
}

func entryID(source string, edges []uint32) string {
	h := sha1.New()
	_, _ = h.Write([]byte(source))
	for _, edge := range edges {
		var buf [4]byte
		buf[0] = byte(edge)
		buf[1] = byte(edge >> 8)
		buf[2] = byte(edge >> 16)
		buf[3] = byte(edge >> 24)
		_, _ = h.Write(buf[:])
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}
