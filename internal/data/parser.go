package data

import (
	"encoding/csv"
	"io"
	"os"
	"strconv"
	"pronabec-distributed/proto"
)

func LoadCSV(path string) ([]*proto.StudentRecord, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	reader := csv.NewReader(file)
	// Omitir el encabezado
	if _, err := reader.Read(); err != nil {
		return nil, err
	}

	var records []*proto.StudentRecord
	for {
		line, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		gpa, _ := strconv.ParseFloat(line[4], 32)
		income, _ := strconv.ParseFloat(line[5], 32)
		assigned, _ := strconv.Atoi(line[7])

		records = append(records, &proto.StudentRecord{
			Id:                  line[0],
			Region:              line[1],
			TipoColegio:         line[2],
			ClasificacionSisfoh: line[3],
			PromedioSecundaria:  float32(gpa),
			IngresoFamiliar:     float32(income),
			BecaPostulada:       line[6],
			AsignacionExitosa:   int32(assigned),
		})
	}
	return records, nil
}
