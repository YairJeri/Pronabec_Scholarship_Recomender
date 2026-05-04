package master

import (
	"context"
	"fmt"
	"log"
	"sort"
	"sync"

	"pronabec-distributed/internal/knn"
	"pronabec-distributed/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// MasterServer maneja el registro de trabajadores y la distribución de datos
type MasterServer struct {
	proto.UnimplementedRegistrationServiceServer
	Mu           sync.RWMutex // Mutex para evitar colisiones entre lectura y escritura de trabajadores
	Workers      map[string]proto.KNNServiceClient
	AllRecords   []*proto.StudentRecord
	Preprocessor *knn.Preprocessor
	IsSharded    bool
}

func NewMasterServer(records []*proto.StudentRecord, preprocessor *knn.Preprocessor) *MasterServer {
	return &MasterServer{
		AllRecords:   records,
		Preprocessor: preprocessor,
		Workers:      make(map[string]proto.KNNServiceClient),
	}
}

func (s *MasterServer) RegisterWorker(ctx context.Context, req *proto.RegisterRequest) (*proto.RegisterResponse, error) {
	conn, err := grpc.NewClient(req.WorkerAddress, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	s.Mu.Lock()
	s.Workers[req.WorkerId] = proto.NewKNNServiceClient(conn)
	s.IsSharded = false
	s.Mu.Unlock()
	return &proto.RegisterResponse{Success: true}, nil
}

func (s *MasterServer) DistributeData() error {
	s.Mu.RLock()
	workerCount := len(s.Workers)
	workers := make(map[string]proto.KNNServiceClient)
	for id, c := range s.Workers {
		workers[id] = c
	}
	s.Mu.RUnlock()

	if workerCount == 0 {
		return fmt.Errorf("no workers")
	}

	shardSize := len(s.AllRecords) / workerCount
	var wg sync.WaitGroup // Sincronizador para esperar a que todos los trabajadores terminen

	i := 0
	for _, client := range workers {
		start := i * shardSize
		end := start + shardSize
		if i == workerCount-1 {
			end = len(s.AllRecords)
		}

		wg.Add(1) // Registramos una tarea pendiente en el WaitGroup
		go func(c proto.KNNServiceClient, data []*proto.StudentRecord) {
			defer wg.Done()
			stream, err := c.LoadData(context.Background())
			if err != nil {
				log.Printf("Failed to open data stream to worker: %v", err)
				return
			}
			batchSize := 10000
			for j := 0; j < len(data); j += batchSize {
				e := j + batchSize
				if e > len(data) {
					e = len(data)
				}
				stream.Send(&proto.DataChunk{Records: data[j:e]})
			}
			stream.CloseAndRecv()
		}(client, s.AllRecords[start:end])
		i++
	}
	wg.Wait()
	s.Mu.Lock()
	s.IsSharded = true
	s.Mu.Unlock()
	return nil
}

func (s *MasterServer) BroadcastSearch(target *proto.StudentRecord, k int) ([]*proto.Neighbor, error) {
	s.Mu.RLock()
	workers := make(map[string]proto.KNNServiceClient)
	for id, c := range s.Workers {
		workers[id] = c
	}
	s.Mu.RUnlock()

	ch := make(chan *proto.SearchResponse, len(workers))
	var wg sync.WaitGroup // Usamos un WaitGroup para lanzar las consultas en paralelo a todo el clúster
	req := &proto.SearchRequest{Target: target, K: int32(k)}

	for _, client := range workers {
		wg.Add(1)
		go func(c proto.KNNServiceClient) {
			defer wg.Done()
			resp, _ := c.Search(context.Background(), req)
			ch <- resp
		}(client)
	}
	wg.Wait()
	close(ch)

	var all []*proto.Neighbor
	for r := range ch {
		if r != nil {
			all = append(all, r.Neighbors...)
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Distance < all[j].Distance })
	if len(all) > k {
		all = all[:k]
	}
	return all, nil
}
