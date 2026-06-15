package engine

import "math"

// CosineSimilarity computes cosine similarity between two 512-dim vectors.
func CosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	var dot, normA, normB float64
	for i := 0; i < len(a) && i < len(b); i++ {
		fa, fb := float64(a[i]), float64(b[i])
		dot += fa * fb
		normA += fa * fa
		normB += fb * fb
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}

// ClusterResult represents a DBSCAN clustering result.
type ClusterResult struct {
	Label    int     // Cluster label (-1 = noise)
	PointIDs []int   // Indices of points in this cluster
}

// DBSCAN performs density-based clustering on face embeddings.
// eps: maximum cosine distance for neighborhood (0.0-1.0, lower = stricter)
// minPoints: minimum points to form a dense region
func DBSCAN(embeddings [][]float32, eps float64, minPoints int) []ClusterResult {
	n := len(embeddings)
	if n == 0 {
		return nil
	}

	// Precompute distance matrix
	dist := make([][]float64, n)
	for i := 0; i < n; i++ {
		dist[i] = make([]float64, n)
		for j := 0; j < n; j++ {
			dist[i][j] = 1.0 - CosineSimilarity(embeddings[i], embeddings[j])
		}
	}

	labels := make([]int, n)
	for i := range labels {
		labels[i] = -2 // -2 = unvisited
	}

	clusterID := 0
	for i := 0; i < n; i++ {
		if labels[i] != -2 {
			continue
		}
		neighbors := regionQuery(dist, i, eps)
		if len(neighbors) < minPoints {
			labels[i] = -1 // noise
			continue
		}
		expandCluster(dist, labels, i, neighbors, clusterID, eps, minPoints)
		clusterID++
	}

	// Group by label
	groups := make(map[int][]int)
	for i, label := range labels {
		groups[label] = append(groups[label], i)
	}

	var results []ClusterResult
	for label, ids := range groups {
		results = append(results, ClusterResult{Label: label, PointIDs: ids})
	}
	return results
}

func regionQuery(dist [][]float64, pointIdx int, eps float64) []int {
	var neighbors []int
	for j := 0; j < len(dist); j++ {
		if dist[pointIdx][j] <= eps {
			neighbors = append(neighbors, j)
		}
	}
	return neighbors
}

func expandCluster(dist [][]float64, labels []int, pointIdx int, neighbors []int, clusterID int, eps float64, minPoints int) {
	labels[pointIdx] = clusterID

	seeds := make([]int, len(neighbors))
	copy(seeds, neighbors)

	for len(seeds) > 0 {
		current := seeds[0]
		seeds = seeds[1:]

		if labels[current] == -2 {
			labels[current] = clusterID
			newNeighbors := regionQuery(dist, current, eps)
			if len(newNeighbors) >= minPoints {
				seeds = append(seeds, newNeighbors...)
			}
		}
	}
}
