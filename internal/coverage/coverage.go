package coverage

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
)

const (
	DefaultSHMSize = 2 * 1024 * 1024
	headerSize     = 4
)

var nextID atomic.Uint32

type Bitmap struct {
	name       string
	path       string
	file       *os.File
	data       []byte
	numEdges   uint32
	bitmapSize int
	virgin     []byte
	crash      []byte
	edgeCounts []uint32
}

type Result struct {
	NewEdges  []uint32
	HitEdges  int
	TotalSeen uint32
}

func NewBitmap(size int) (*Bitmap, error) {
	if size <= 0 {
		size = DefaultSHMSize
	}
	if size < 64*1024 {
		return nil, errors.New("coverage shared memory must be at least 65536 bytes")
	}
	name := fmt.Sprintf("shm_id_%d_%d", os.Getpid(), nextID.Add(1))
	path := filepath.Join("/dev/shm", name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := file.Truncate(int64(size)); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return nil, err
	}
	data, err := syscall.Mmap(int(file.Fd()), 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return nil, err
	}
	return &Bitmap{name: name, path: path, file: file, data: data}, nil
}

func (b *Bitmap) Name() string {
	return b.name
}

func (b *Bitmap) Env() map[string]string {
	return map[string]string{"SHM_ID": b.name}
}

func (b *Bitmap) Close() error {
	var err error
	if b.data != nil {
		err = syscall.Munmap(b.data)
		b.data = nil
	}
	if b.file != nil {
		if closeErr := b.file.Close(); err == nil {
			err = closeErr
		}
		b.file = nil
	}
	if b.path != "" {
		if removeErr := os.Remove(b.path); err == nil && removeErr != nil && !os.IsNotExist(removeErr) {
			err = removeErr
		}
	}
	return err
}

func (b *Bitmap) FinishInitialization(trackEdges bool) error {
	if len(b.data) < headerSize {
		return errors.New("coverage mapping is too small")
	}
	numEdges := binary.LittleEndian.Uint32(b.data[:headerSize])
	if numEdges == 0 {
		return errors.New("coverage bitmap has zero edges; target instrumentation did not initialize")
	}
	numEdges++
	if int((numEdges+7)/8)+headerSize > len(b.data) {
		return fmt.Errorf("coverage bitmap has too many edges: %d", numEdges)
	}
	bitmapSize := int((numEdges + 7) / 8)
	if rem := bitmapSize % 8; rem != 0 {
		bitmapSize += 8 - rem
	}
	b.numEdges = numEdges
	b.bitmapSize = bitmapSize
	b.virgin = make([]byte, bitmapSize)
	b.crash = make([]byte, bitmapSize)
	for i := range b.virgin {
		b.virgin[i] = 0xff
		b.crash[i] = 0xff
	}
	clearBit(b.virgin, 0)
	clearBit(b.crash, 0)
	if trackEdges {
		b.edgeCounts = make([]uint32, numEdges)
	}
	return nil
}

func (b *Bitmap) Initialized() bool {
	return b.bitmapSize > 0
}

func (b *Bitmap) Clear() {
	if b.bitmapSize == 0 {
		return
	}
	clear(b.edges())
}

func (b *Bitmap) Evaluate() Result {
	return b.evaluate(b.virgin)
}

func (b *Bitmap) EvaluateCrash() Result {
	return b.evaluate(b.crash)
}

func (b *Bitmap) EdgeCounts() []uint32 {
	out := make([]uint32, len(b.edgeCounts))
	copy(out, b.edgeCounts)
	return out
}

func (b *Bitmap) NumEdges() uint32 {
	return b.numEdges
}

func (b *Bitmap) evaluate(virgin []byte) Result {
	if b.bitmapSize == 0 {
		return Result{}
	}
	current := b.edges()
	result := Result{}
	for byteIndex, value := range current {
		if value == 0 {
			continue
		}
		for bit := 0; bit < 8; bit++ {
			if value&(1<<bit) == 0 {
				continue
			}
			edge := uint32(byteIndex*8 + bit)
			if edge >= b.numEdges {
				continue
			}
			result.HitEdges++
			if b.edgeCounts != nil {
				b.edgeCounts[edge]++
			}
			if virgin[byteIndex]&(1<<bit) != 0 {
				clearBit(virgin, edge)
				result.NewEdges = append(result.NewEdges, edge)
				result.TotalSeen++
			}
		}
	}
	return result
}

func (b *Bitmap) edges() []byte {
	return b.data[headerSize : headerSize+b.bitmapSize]
}

func clearBit(bits []byte, index uint32) {
	bits[index/8] &^= 1 << (index % 8)
}
