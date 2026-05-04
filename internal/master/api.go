package master

import (
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"pronabec-distributed/internal/knn"
	"pronabec-distributed/proto"
)

// SetupRoutes registra todos los puntos finales (endpoints) HTTP para el nodo Maestro
func (s *MasterServer) SetupRoutes() {
	http.HandleFunc("/api/benchmark/seq", s.handleBenchmarkSeq)
	http.HandleFunc("/api/benchmark/par", s.handleBenchmarkPar)
	http.HandleFunc("/api/pca", s.handlePCAState)
	http.HandleFunc("/api/search", s.handleSearchAPI)
	http.HandleFunc("/api/distribute", s.handleDistribute)
	http.HandleFunc("/api/status", s.handleStatus)
}

func (s *MasterServer) handleBenchmarkSeq(w http.ResponseWriter, r *http.Request) {
	startSeq := time.Now()
	var seqSum int64
	for _, rec := range s.AllRecords {
		v := s.Preprocessor.ToFeatureVector(rec)
		if v[0] > 0 {
			seqSum++
		}
	}
	w.Header().Set("Access-Control-Allow-Origin", "*")
	json.NewEncoder(w).Encode(map[string]interface{}{"time_ms": time.Since(startSeq).Milliseconds()})
}

func (s *MasterServer) handleBenchmarkPar(w http.ResponseWriter, r *http.Request) {
	startPar := time.Now()
	numCPUs := runtime.NumCPU()
	recordsPerCPU := len(s.AllRecords) / numCPUs
	var wg sync.WaitGroup // Sincronización para procesamiento multinúcleo local
	var parSum int64

	for wIdx := 0; wIdx < numCPUs; wIdx++ {
		startIdx := wIdx * recordsPerCPU
		endIdx := startIdx + recordsPerCPU
		if wIdx == numCPUs-1 {
			endIdx = len(s.AllRecords)
		}
		wg.Add(1)
		go func(start, end int) {
			defer wg.Done()
			var localSum int64
			for i := start; i < end; i++ {
				v := s.Preprocessor.ToFeatureVector(s.AllRecords[i])
				if v[0] > 0 {
					localSum++
				}
			}
			atomic.AddInt64(&parSum, localSum) // Operación atómica para sumar de forma segura entre hilos
		}(startIdx, endIdx)
	}
	wg.Wait()
	w.Header().Set("Access-Control-Allow-Origin", "*")
	json.NewEncoder(w).Encode(map[string]interface{}{"time_ms": time.Since(startPar).Milliseconds()})
}

func (s *MasterServer) handlePCAState(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.Preprocessor.ExportState())
}

func (s *MasterServer) handleDistribute(w http.ResponseWriter, r *http.Request) {
	s.DistributeData()
	w.Header().Set("Access-Control-Allow-Origin", "*")
	fmt.Fprintln(w, "OK")
}

func (s *MasterServer) handleStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	s.Mu.RLock()
	defer s.Mu.RUnlock()
	json.NewEncoder(w).Encode(map[string]interface{}{
		"worker_count":  len(s.Workers),
		"is_sharded":    s.IsSharded,
		"total_records": len(s.AllRecords),
	})
}

func (s *MasterServer) handleSearchAPI(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target *proto.StudentRecord `json:"target"`
		K      int                  `json:"k"`
		Mode   string               `json:"mode"`
	}
	json.NewDecoder(r.Body).Decode(&req)

	type Ranking struct {
		Beca        string  `json:"beca"`
		Score       float64 `json:"score"`
		SuccessRate float64 `json:"success_rate"`
	}
	var ranking []Ranking
	var bestNeighbors []*proto.Neighbor
	bestScore := -1.0

	startBench := time.Now()

	// Pre-calcular vectores secuenciales una vez si está en modo secuencial
	var tempVectors [][]float64
	if req.Mode == "sequential" {
		tempVectors = make([][]float64, len(s.AllRecords))
		for i, rec := range s.AllRecords {
			tempVectors[i] = s.Preprocessor.ToFeatureVector(rec)
		}
	}

	for _, beca := range s.Preprocessor.Becas {
		simTarget := &proto.StudentRecord{
			Id:                  req.Target.Id,
			Region:              req.Target.Region,
			TipoColegio:         req.Target.TipoColegio,
			ClasificacionSisfoh: req.Target.ClasificacionSisfoh,
			PromedioSecundaria:  req.Target.PromedioSecundaria,
			IngresoFamiliar:     req.Target.IngresoFamiliar,
			BecaPostulada:       beca, // Beca simulada
			AsignacionExitosa:   req.Target.AsignacionExitosa,
		}

		var neighbors []*proto.Neighbor
		if req.Mode == "sequential" {
			targetVec := s.Preprocessor.ToFeatureVector(simTarget)
			neighbors = knn.GetLocalTopK(targetVec, s.AllRecords, tempVectors, int(req.K))
		} else {
			neighbors, _ = s.BroadcastSearch(simTarget, int(req.K))
		}

		// Calculamos el puntaje de la beca basado en la similitud de los vecinos exitosos
		var successWeight, totalWeight float64
		successCount := 0

		for _, n := range neighbors {
			weight := 1.0 / (float64(n.Distance) + 1e-5)
			totalWeight += weight
			if n.Student.AsignacionExitosa == 1 {
				successWeight += weight
				successCount++
			}
		}

		score := 0.0
		if totalWeight > 0 {
			score = successWeight / totalWeight
		}

		rate := 0.0
		if len(neighbors) > 0 {
			rate = float64(successCount) / float64(len(neighbors)) * 100.0
		}

		ranking = append(ranking, Ranking{Beca: beca, Score: score * 100.0, SuccessRate: rate})

		if score > bestScore {
			bestScore = score
			bestNeighbors = neighbors
		}
	}
	elapsed := time.Since(startBench)

	sort.Slice(ranking, func(i, j int) bool { return ranking[i].Score > ranking[j].Score })

	s.Mu.RLock()
	workerCount := len(s.Workers)
	s.Mu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"ranking":   ranking,
		"time_ms":   elapsed.Milliseconds(),
		"workers":   workerCount,
		"neighbors": bestNeighbors,
	})
}
