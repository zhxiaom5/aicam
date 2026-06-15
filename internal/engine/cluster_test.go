package engine

import (
	"math"
	"testing"
)

func TestCosineSimilarity(t *testing.T) {
	a := []float32{1, 0, 0}
	b := []float32{1, 0, 0} // same direction
	sim := CosineSimilarity(a, b)
	if math.Abs(sim-1.0) > 0.001 {
		t.Errorf("expected similarity ~1.0, got %f", sim)
	}

	c := []float32{-1, 0, 0} // opposite
	sim2 := CosineSimilarity(a, c)
	if math.Abs(sim2+1.0) > 0.001 {
		t.Errorf("expected similarity ~-1.0, got %f", sim2)
	}

	d := []float32{0, 1, 0} // orthogonal
	sim3 := CosineSimilarity(a, d)
	if math.Abs(sim3) > 0.001 {
		t.Errorf("expected similarity ~0.0, got %f", sim3)
	}
}

func TestDBSCAN_ClustersSimilar(t *testing.T) {
	// TC-020: verify clustering groups similar embeddings
	points := [][]float32{
		{1, 0, 0}, {0.95, 0.1, 0}, {0.9, 0.2, 0}, // cluster A (similar)
		{0, 1, 0}, {0.1, 0.95, 0}, {0.2, 0.9, 0}, // cluster B (similar)
		{1, 1, 0}, {-1, 0, 0},                      // noise points
	}
	results := DBSCAN(points, 0.2, 2)

	clusterCount := len(results)
	if clusterCount < 2 {
		t.Errorf("expected at least 2 clusters, got %d", clusterCount)
	}

	// Verify each cluster has at least 2 points (minPoints=2)
	for _, r := range results {
		if r.Label != -1 && len(r.PointIDs) < 2 {
			t.Errorf("cluster %d should have >=2 points, got %d", r.Label, len(r.PointIDs))
		}
	}
	_ = clusterCount
}

func TestDBSCAN_AllNoise(t *testing.T) {
	// All points far apart -> all noise
	points := [][]float32{
		{1, 0, 0},
		{0, 1, 0},
		{0, 0, 1},
	}
	results := DBSCAN(points, 0.1, 2)
	for _, r := range results {
		if r.Label != -1 && len(r.PointIDs) > 1 {
			t.Errorf("expected no clusters for distant points")
		}
	}
}

func TestDBSCAN_EmptyInput(t *testing.T) {
	results := DBSCAN(nil, 0.3, 3)
	if results != nil {
		t.Error("expected nil for empty input")
	}
}
