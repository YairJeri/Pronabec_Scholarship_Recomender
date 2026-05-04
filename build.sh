#!/bin/bash
echo "Building PRONABEC Distributed KNN..."
mkdir -p bin
go build -o bin/master cmd/master/main.go
go build -o bin/worker cmd/worker/main.go
echo "Done! Binaries are in the bin/ folder."
