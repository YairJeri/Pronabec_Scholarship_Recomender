package knn

import (
	"container/heap"
	"pronabec-distributed/proto"
)

type NeighborHeap []*proto.Neighbor

func (h NeighborHeap) Len() int           { return len(h) }
func (h NeighborHeap) Less(i, j int) bool { return h[i].Distance > h[j].Distance }
func (h NeighborHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }

func (h *NeighborHeap) Push(x interface{}) {
	*h = append(*h, x.(*proto.Neighbor))
}

func (h *NeighborHeap) Pop() interface{} {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[0 : n-1]
	return x
}

// GetLocalTopK ahora utiliza vectores de características precalculados para mayor eficiencia
func GetLocalTopK(targetVec []float64, records []*proto.StudentRecord, recordVectors [][]float64, k int) []*proto.Neighbor {
	h := &NeighborHeap{}
	heap.Init(h)

	for i, rec := range records {
		dist := EuclideanDistance(targetVec, recordVectors[i])

		neighbor := &proto.Neighbor{
			Student:  rec,
			Distance: float32(dist),
		}

		if h.Len() < k {
			heap.Push(h, neighbor)
		} else {
			if float32(dist) < (*h)[0].Distance {
				heap.Pop(h)
				heap.Push(h, neighbor)
			}
		}
	}

	res := make([]*proto.Neighbor, h.Len())
	for i := len(res) - 1; i >= 0; i-- {
		res[i] = heap.Pop(h).(*proto.Neighbor)
	}
	return res
}
