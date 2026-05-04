package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"runtime"
	"sync"
	"time"

	"github.com/google/uuid"
	"pronabec-distributed/internal/knn"
	"pronabec-distributed/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type workerServer struct {
	proto.UnimplementedKNNServiceServer
	mu            sync.RWMutex
	records       []*proto.StudentRecord
	recordVectors [][]float64
	preprocessor  *knn.Preprocessor
	id            string
	masterHttp    string
}

func (s *workerServer) LoadData(stream proto.KNNService_LoadDataServer) error {
	s.mu.Lock()
	s.records = nil
	s.recordVectors = nil
	s.mu.Unlock()

	log.Println("Receiving data shard...")
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		s.mu.Lock()
		s.records = append(s.records, chunk.Records...)
		s.mu.Unlock()
	}

	// Obtener el estado de PCA del Maestro antes del preprocesamiento
	resp, err := http.Get(fmt.Sprintf("http://%s/api/pca", s.masterHttp))
	if err == nil {
		var state map[string]interface{}
		if err := json.NewDecoder(resp.Body).Decode(&state); err == nil {
			s.preprocessor.ImportState(state)
			log.Println("Successfully synced PCA state from Master")
		}
		resp.Body.Close()
	} else {
		log.Printf("Failed to sync PCA state: %v", err)
	}

	// Procesamiento en paralelo utilizando los núcleos disponibles del CPU
	log.Printf("Starting parallel preprocessing for %d records...", len(s.records))
	start := time.Now()
	
	s.recordVectors = make([][]float64, len(s.records))
	numWorkers := runtime.NumCPU()
	var wg sync.WaitGroup
	
	// Crear canal de trabajos (jobs)
	jobs := make(chan int, len(s.records))
	for i := range s.records {
		jobs <- i
	}
	close(jobs)

	for w := 0; w < numWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				s.recordVectors[i] = s.preprocessor.ToFeatureVector(s.records[i])
			}
		}()
	}
	wg.Wait()

	log.Printf("Preprocessing complete in %v using %d cores", time.Since(start), numWorkers)
	return stream.SendAndClose(&proto.LoadDataResponse{TotalRecords: int32(len(s.records))})
}

func (s *workerServer) Search(ctx context.Context, req *proto.SearchRequest) (*proto.SearchResponse, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	start := time.Now()
	targetVec := s.preprocessor.ToFeatureVector(req.Target)
	
	topK := knn.GetLocalTopK(targetVec, s.records, s.recordVectors, int(req.K))
	elapsed := time.Since(start)

	return &proto.SearchResponse{
		Neighbors:           topK,
		WorkerId:            s.id,
		ComputationTimeMs: int64(elapsed.Milliseconds()),
	}, nil
}

func main() {
	masterAddr := flag.String("master", "localhost:9000", "Dirección gRPC del nodo maestro")
	masterHttp := flag.String("master-http", "localhost:8080", "Dirección HTTP del nodo maestro (para sincronización de PCA)")
	port := flag.Int("port", 0, "Puerto para escuchar")
	flag.Parse()

	workerID := fmt.Sprintf("worker-%s", uuid.New().String()[:8])
	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", *port))
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	server := &workerServer{
		id:           workerID,
		preprocessor: knn.NewPreprocessor(),
		masterHttp:   *masterHttp,
	}

	grpcServer := grpc.NewServer()
	proto.RegisterKNNServiceServer(grpcServer, server)

	go func() {
		log.Printf("Worker %s listening on %s", workerID, lis.Addr().String())
		grpcServer.Serve(lis)
	}()

	conn, err := grpc.NewClient(*masterAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("did not connect: %v", err)
	}
	
	regClient := proto.NewRegistrationServiceClient(conn)
	
	// Obtener IP local para el registro
	host := "127.0.0.1"
	if conn, err := net.Dial("udp", "8.8.8.8:80"); err == nil {
		host = conn.LocalAddr().(*net.UDPAddr).IP.String()
		conn.Close()
	}

	regClient.RegisterWorker(context.Background(), &proto.RegisterRequest{
		WorkerId:      workerID,
		WorkerAddress: fmt.Sprintf("%s:%d", host, lis.Addr().(*net.TCPAddr).Port),
	})

	log.Println("Ready.")
	select {}
}
