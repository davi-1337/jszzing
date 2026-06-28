package coverage

import (
	"encoding/binary"
	"testing"
)

func TestBitmapEvaluateFindsNewEdges(t *testing.T) {
	b, err := NewBitmap(64 * 1024)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	binary.LittleEndian.PutUint32(b.data[:4], 128)
	if err := b.FinishInitialization(true); err != nil {
		t.Fatal(err)
	}

	setEdgeForTest(b, 3)
	setEdgeForTest(b, 64)
	got := b.Evaluate()
	if len(got.NewEdges) != 2 {
		t.Fatalf("new edges = %v, want 2", got.NewEdges)
	}
	if got.HitEdges != 2 {
		t.Fatalf("hit edges = %d, want 2", got.HitEdges)
	}

	got = b.Evaluate()
	if len(got.NewEdges) != 0 {
		t.Fatalf("new edges repeated: %v", got.NewEdges)
	}
	counts := b.EdgeCounts()
	if counts[3] != 2 || counts[64] != 2 {
		t.Fatalf("edge counts not tracked: edge3=%d edge64=%d", counts[3], counts[64])
	}
}

func TestBitmapClear(t *testing.T) {
	b, err := NewBitmap(64 * 1024)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	binary.LittleEndian.PutUint32(b.data[:4], 32)
	if err := b.FinishInitialization(false); err != nil {
		t.Fatal(err)
	}
	setEdgeForTest(b, 8)
	b.Clear()
	if got := b.Evaluate(); got.HitEdges != 0 {
		t.Fatalf("hit edges after clear = %d", got.HitEdges)
	}
}

func setEdgeForTest(b *Bitmap, edge uint32) {
	b.edges()[edge/8] |= 1 << (edge % 8)
}
