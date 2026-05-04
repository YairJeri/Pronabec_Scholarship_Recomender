package main

import (
	"flag"
	"log"
	"net"
	"net/http"

	"pronabec-distributed/internal/data"
	"pronabec-distributed/internal/knn"
	"pronabec-distributed/internal/master"
	"pronabec-distributed/proto"
	"google.golang.org/grpc"
)

func main() {
	// Analizar flags de CLI para evitar rutas estáticas (hardcoded)
	datasetPath := flag.String("dataset", "data/pronabec_dataset_1M.csv", "Ruta al archivo CSV del conjunto de datos PRONABEC")
	uiPath := flag.String("ui", "ui", "Ruta a la carpeta de la interfaz de usuario (UI)")
	grpcPort := flag.String("grpc", "9000", "Puerto para la comunicación del clúster gRPC")
	httpPort := flag.String("http", "8080", "Puerto para el panel de control HTTP y API")
	flag.Parse()

	log.Printf("Loading and preprocessing dataset from %s...", *datasetPath)
	records, err := data.LoadCSV(*datasetPath)
	if err != nil {
		log.Fatalf("Failed to load dataset: %v", err)
	}

	p := knn.NewPreprocessor()
	p.Fit(records)

	// Inicializar el Servidor Maestro modularizado
	server := master.NewMasterServer(records, p)

	// Iniciar el Servidor gRPC para el clúster
	lis, err := net.Listen("tcp", ":"+*grpcPort)
	if err != nil {
		log.Fatalf("Failed to listen on gRPC port: %v", err)
	}
	grpcServer := grpc.NewServer()
	proto.RegisterRegistrationServiceServer(grpcServer, server)

	// Configurar rutas HTTP y UI modularizadas
	server.SetupRoutes()
	http.Handle("/", http.FileServer(http.Dir(*uiPath)))

	// Iniciar el Servidor HTTP
	go func() {
		log.Printf("Starting HTTP dashboard at http://localhost:%s", *httpPort)
		if err := http.ListenAndServe(":"+*httpPort, nil); err != nil {
			log.Fatalf("HTTP server failed: %v", err)
		}
	}()

	log.Printf("Master Node ready. gRPC Cluster listening on port %s", *grpcPort)
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("gRPC server failed: %v", err)
	}
}
