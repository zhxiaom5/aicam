package engine

import (
	"testing"

	"github.com/zhxiaom5/aicam/internal/db"
)

func TestEncodeDecodeEmbedding(t *testing.T) {
	original := make([]float32, 512)
	for i := range original {
		original[i] = float32(i) / 512.0
	}
	data := EncodeEmbedding(original)
	if len(data) != 2048 {
		t.Errorf("expected 2048 bytes, got %d", len(data))
	}
	decoded := DecodeEmbedding(data)
	if len(decoded) != 512 {
		t.Errorf("expected 512 floats, got %d", len(decoded))
	}
	for i := range original {
		if original[i] != decoded[i] {
			t.Errorf("mismatch at %d: %f vs %f", i, original[i], decoded[i])
			break
		}
	}
}

func TestFindBestMatch(t *testing.T) {
	// Create 3 person embeddings
	emb1 := EncodeEmbedding([]float32{1, 0, 0, 0, 0, 0, 0, 0})
	emb2 := EncodeEmbedding([]float32{0, 1, 0, 0, 0, 0, 0, 0})
	emb3 := EncodeEmbedding([]float32{0, 0, 1, 0, 0, 0, 0, 0})
	persons := []db.Person{
		{ID: 1, Label: "alice", FaceEmbedding: emb1},
		{ID: 2, Label: "bob", FaceEmbedding: emb2},
		{ID: 3, Label: "charlie", FaceEmbedding: emb3},
	}

	// Query close to alice -> should match alice
	query := []float32{0.95, 0.05, 0, 0, 0, 0, 0, 0}
	match := FindBestMatch(query, persons, 0.6)
	if match == nil || match.ID != 1 {
		t.Error("expected to match alice (ID=1)")
	}

	// Query close to nothing -> should return nil
	query2 := []float32{1, 1, 1, 1, 0, 0, 0, 0}
	match2 := FindBestMatch(query2, persons, 0.6)
	if match2 != nil {
		t.Errorf("expected no match, got person %d", match2.ID)
	}
}

func TestFindBestMatchEmpty(t *testing.T) {
	match := FindBestMatch([]float32{1, 0, 0}, nil, 0.6)
	if match != nil {
		t.Error("expected nil for empty persons list")
	}
}
