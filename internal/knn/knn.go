package knn

import (
	"math"
)

// EuclideanDistance calcula la distancia euclidiana entre dos vectores de características.
// Esta es la métrica base para determinar la similitud en el algoritmo KNN.
func EuclideanDistance(v1, v2 []float64) float64 {
	sum := 0.0
	for i := range v1 {
		diff := v1[i] - v2[i]
		sum += diff * diff
	}
	return math.Sqrt(sum)
}
