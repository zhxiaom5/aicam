package engine

import (
	"encoding/binary"
	"math"

	"github.com/zhxiaom5/aicam/internal/db"
)

// EncodeEmbedding converts a []float32 embedding to a []byte BLOB (2048 bytes).
func EncodeEmbedding(emb []float32) []byte {
	data := make([]byte, 512*4)
	for i, v := range emb {
		binary.LittleEndian.PutUint32(data[i*4:], math.Float32bits(v))
	}
	return data
}

// DecodeEmbedding converts a []byte BLOB back to a []float32 embedding.
func DecodeEmbedding(data []byte) []float32 {
	if len(data) < 512*4 {
		return nil
	}
	emb := make([]float32, 512)
	for i := range emb {
		emb[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[i*4:]))
	}
	return emb
}

// MatchResult holds the result of a face matching operation.
type MatchResult struct {
	PersonID int
	NewPerson bool
}

// FindBestMatch compares a face embedding against existing persons.
// Returns the best match with similarity >= threshold, or nil if no match.
func FindBestMatch(embedding []float32, persons []db.Person, threshold float64) *db.Person {
	var bestPerson *db.Person
	bestSim := threshold
	for _, p := range persons {
		if p.FaceEmbedding == nil {
			continue
		}
		existing := DecodeEmbedding(p.FaceEmbedding)
		if existing == nil {
			continue
		}
		sim := CosineSimilarity(embedding, existing)
		if sim >= bestSim {
			bestSim = sim
			bestPerson = &p
		}
	}
	return bestPerson
}
