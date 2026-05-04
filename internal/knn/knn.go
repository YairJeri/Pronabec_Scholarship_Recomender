package knn

import (
	"log"
	"math"
	"sort"
	"pronabec-distributed/proto"
)

// Preprocessor se encarga de transformar los datos brutos a vectores numéricos (encoding, scaling, PCA)
type Preprocessor struct {
	Regions  []string
	Schools  []string
	Sisfohs  []string
	Becas    []string

	meanGPA    float64
	stdGPA     float64
	meanIncome float64
	stdIncome  float64

	isFitted   bool
	pcaMatrix  [][]float64 // 38 x 30
}

func (p *Preprocessor) ExportState() map[string]interface{} {
	return map[string]interface{}{
		"meanGPA":    p.meanGPA,
		"stdGPA":     p.stdGPA,
		"meanIncome": p.meanIncome,
		"stdIncome":  p.stdIncome,
		"pcaMatrix":  p.pcaMatrix,
		"isFitted":   p.isFitted,
	}
}

func (p *Preprocessor) ImportState(state map[string]interface{}) {
	p.meanGPA = state["meanGPA"].(float64)
	p.stdGPA = state["stdGPA"].(float64)
	p.meanIncome = state["meanIncome"].(float64)
	p.stdIncome = state["stdIncome"].(float64)
	p.isFitted = state["isFitted"].(bool)

	rawPca := state["pcaMatrix"].([]interface{})
	p.pcaMatrix = make([][]float64, len(rawPca))
	for i, row := range rawPca {
		r := row.([]interface{})
		p.pcaMatrix[i] = make([]float64, len(r))
		for j, val := range r {
			p.pcaMatrix[i][j] = val.(float64)
		}
	}
}

func NewPreprocessor() *Preprocessor {
	return &Preprocessor{
		Regions: []string{"Amazonas", "Ancash", "Apurimac", "Arequipa", "Ayacucho", "Cajamarca", "Callao", "Cusco", "Huancavelica", "Huanuco", "Ica", "Junin", "La Libertad", "Lambayeque", "Lima", "Loreto", "Madre de Dios", "Moquegua", "Pasco", "Piura", "Puno", "San Martin", "Tacna", "Tumbes", "Ucayali"},
		Schools: []string{"COAR", "EBR Privado", "EBA Publico", "EBR Publico"},
		Sisfohs: []string{"Pobreza Extrema", "Pobreza", "No Pobre"},
		Becas:   []string{"Beca 18", "Beca Permanencia", "Beca Continuidad", "Credito Talento"},
	}
}

func (p *Preprocessor) Fit(records []*proto.StudentRecord) {
	log.Println("Calculando parámetros de normalización y matriz PCA...")
	n := float64(len(records))
	
	// 1. Calcular Media (Mean)
	var sumGPA, sumIncome float64
	for _, r := range records {
		sumGPA += float64(r.PromedioSecundaria)
		sumIncome += float64(r.IngresoFamiliar)
	}
	p.meanGPA = sumGPA / n
	p.meanIncome = sumIncome / n

	// 2. Calcular Desviación Estándar (StdDev)
	var sqSumGPA, sqSumIncome float64
	for _, r := range records {
		diffGPA := float64(r.PromedioSecundaria) - p.meanGPA
		diffIncome := float64(r.IngresoFamiliar) - p.meanIncome
		sqSumGPA += diffGPA * diffGPA
		sqSumIncome += diffIncome * diffIncome
	}
	p.stdGPA = math.Sqrt(sqSumGPA / n)
	if p.stdGPA == 0 { p.stdGPA = 1 }
	p.stdIncome = math.Sqrt(sqSumIncome / n)
	if p.stdIncome == 0 { p.stdIncome = 1 }

	dim := 2 + len(p.Regions) + len(p.Schools) + len(p.Sisfohs) + len(p.Becas) // 2 + 25 + 4 + 3 + 4 = 38
	
	// Calcular medias para TODAS las 38 dimensiones
	means := make([]float64, dim)
	for _, r := range records {
		vec := p.toRawVector(r)
		for i := 0; i < dim; i++ {
			means[i] += vec[i]
		}
	}
	for i := 0; i < dim; i++ {
		means[i] /= n
	}

	// Calcular Matriz de Covarianza (38 x 38)
	cov := make([][]float64, dim)
	for i := 0; i < dim; i++ {
		cov[i] = make([]float64, dim)
	}

	for _, r := range records {
		vec := p.toRawVector(r)
		for i := 0; i < dim; i++ {
			vec[i] -= means[i] // Centrar los datos
		}
		for i := 0; i < dim; i++ {
			for j := i; j < dim; j++ {
				cov[i][j] += vec[i] * vec[j]
			}
		}
	}

	for i := 0; i < dim; i++ {
		for j := i; j < dim; j++ {
			cov[i][j] /= (n - 1)
			cov[j][i] = cov[i][j] // Simétrica
		}
	}

	// 4. Descomposición de Eigenvalores (Jacobi)
	eigenvalues, eigenvectors := Jacobi(cov)

	// 5. Ordenar por eigenvalores (descendente)
	type eigenPair struct {
		val float64
		vec []float64
	}
	pairs := make([]eigenPair, dim)
	for i := 0; i < dim; i++ {
		vec := make([]float64, dim)
		for j := 0; j < dim; j++ {
			vec[j] = eigenvectors[j][i] // column i
		}
		pairs[i] = eigenPair{val: eigenvalues[i], vec: vec}
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].val > pairs[j].val })

	// Reducimos a los 30 componentes principales para optimizar el cálculo de distancias
	nComps := 30
	if nComps > dim { nComps = dim }
	p.pcaMatrix = make([][]float64, dim)
	for i := 0; i < dim; i++ {
		p.pcaMatrix[i] = make([]float64, nComps)
		for j := 0; j < nComps; j++ {
			p.pcaMatrix[i][j] = pairs[j].vec[i]
		}
	}

	p.isFitted = true
	log.Println("PCA Fit complete. Matrix 38x30 ready.")
}

func (p *Preprocessor) toRawVector(s *proto.StudentRecord) []float64 {
	vec := make([]float64, 0, 38)

	if !p.isFitted {
		vec = append(vec, float64(s.PromedioSecundaria))
		vec = append(vec, float64(s.IngresoFamiliar))
	} else {
		vec = append(vec, (float64(s.PromedioSecundaria)-p.meanGPA)/p.stdGPA)
		vec = append(vec, (float64(s.IngresoFamiliar)-p.meanIncome)/p.stdIncome)
	}

	for _, r := range p.Regions {
		if s.Region == r { vec = append(vec, 1.0) } else { vec = append(vec, 0.0) }
	}
	for _, sc := range p.Schools {
		if s.TipoColegio == sc { vec = append(vec, 1.0) } else { vec = append(vec, 0.0) }
	}
	for _, sis := range p.Sisfohs {
		if s.ClasificacionSisfoh == sis { vec = append(vec, 1.0) } else { vec = append(vec, 0.0) }
	}
	for _, b := range p.Becas {
		if s.BecaPostulada == b { vec = append(vec, 1.0) } else { vec = append(vec, 0.0) }
	}

	return vec
}

func (p *Preprocessor) ToFeatureVector(s *proto.StudentRecord) []float64 {
	raw := p.toRawVector(s)
	if !p.isFitted {
		return raw 
	}

	// Multiplicación de matrices: (1 x 38) * (38 x 30) = (1 x 30)
	pcaVec := make([]float64, 30)
	for j := 0; j < 30; j++ {
		for i := 0; i < 38; i++ {
			pcaVec[j] += raw[i] * p.pcaMatrix[i][j]
		}
	}
	return pcaVec
}

func Jacobi(cov [][]float64) (eigenvalues []float64, eigenvectors [][]float64) {
	n := len(cov)
	eigenvectors = make([][]float64, n)
	A := make([][]float64, n)
	for i := range eigenvectors {
		eigenvectors[i] = make([]float64, n)
		eigenvectors[i][i] = 1.0
		A[i] = make([]float64, n)
		copy(A[i], cov[i])
	}

	maxIter := 1000
	for iter := 0; iter < maxIter; iter++ {
		var maxVal float64
		var p, q int
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				val := math.Abs(A[i][j])
				if val > maxVal {
					maxVal = val
					p = i
					q = j
				}
			}
		}

		if maxVal < 1e-9 { break }

		theta := 0.5 * math.Atan2(2.0*A[p][q], A[q][q]-A[p][p])
		c := math.Cos(theta)
		s := math.Sin(theta)

		for i := 0; i < n; i++ {
			if i != p && i != q {
				A_ip := A[i][p]
				A_iq := A[i][q]
				A[i][p] = c*A_ip - s*A_iq
				A[p][i] = A[i][p]
				A[i][q] = s*A_ip + c*A_iq
				A[q][i] = A[i][q]
			}
		}
		
		A_pp := A[p][p]
		A_qq := A[q][q]
		A[p][p] = c*c*A_pp - 2.0*s*c*A[p][q] + s*s*A_qq
		A[q][q] = s*s*A_pp + 2.0*s*c*A[p][q] + c*c*A_qq
		A[p][q] = 0.0
		A[q][p] = 0.0

		for i := 0; i < n; i++ {
			E_ip := eigenvectors[i][p]
			E_iq := eigenvectors[i][q]
			eigenvectors[i][p] = c*E_ip - s*E_iq
			eigenvectors[i][q] = s*E_ip + c*E_iq
		}
	}

	eigenvalues = make([]float64, n)
	for i := 0; i < n; i++ {
		eigenvalues[i] = A[i][i]
	}
	return
}

func EuclideanDistance(v1, v2 []float64) float64 {
	sum := 0.0
	for i := range v1 {
		diff := v1[i] - v2[i]
		sum += diff * diff
	}
	return math.Sqrt(sum)
}
