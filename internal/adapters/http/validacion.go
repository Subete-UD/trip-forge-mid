package httpapi

import "math"

// ErrorValidacion describe una entrada inválida y el campo que la origina.
// Es un error de transporte: el caso de uso nunca lo ve.
type ErrorValidacion struct {
	Campo  string
	Motivo string
}

// Error implementa la interfaz error.
func (e *ErrorValidacion) Error() string {
	if e.Campo == "" {
		return e.Motivo
	}
	return e.Campo + ": " + e.Motivo
}

func campoInvalido(campo, motivo string) error {
	return &ErrorValidacion{Campo: campo, Motivo: motivo}
}

const (
	// TipoPunto es el valor obligatorio de "type" para un punto GeoJSON.
	TipoPunto = "Point"
)

// Punto es un punto GeoJSON con coordenadas [longitud, latitud].
type Punto struct {
	Type        string    `json:"type"`
	Coordinates []float64 `json:"coordinates"`
}

// ValidarPunto comprueba un extremo GeoJSON de una solicitud vial.
func ValidarPunto(campo string, punto Punto) error {
	if punto.Type != TipoPunto {
		return campoInvalido(campo+".type", `debe ser "Point"`)
	}
	return validarCoordenadas(campo+".coordinates", punto.Coordinates)
}

func validarCoordenadas(campo string, coordenadas []float64) error {
	if len(coordenadas) != 2 {
		return campoInvalido(campo, "debe ser [longitud, latitud]")
	}
	longitud, latitud := coordenadas[0], coordenadas[1]
	if math.IsNaN(longitud) || math.IsInf(longitud, 0) || longitud < -180 || longitud > 180 {
		return campoInvalido(campo, "la longitud debe estar entre -180 y 180")
	}
	if math.IsNaN(latitud) || math.IsInf(latitud, 0) || latitud < -90 || latitud > 90 {
		return campoInvalido(campo, "la latitud debe estar entre -90 y 90")
	}
	return nil
}
