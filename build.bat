@echo off
echo Building PRONABEC Distributed KNN for Windows...
mkdir bin 2>nul
go build -o bin/master.exe cmd/master/main.go
go build -o bin/worker.exe cmd/worker/main.go
echo Done! Binaries are in the bin/ folder.
pause
