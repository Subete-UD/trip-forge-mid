package rutas

import (
	"fmt"
	"math"
)

// ValidarTrazado comprueba el LineString devuelto por un proveedor vial.
func ValidarTrazado(trazado LineString) error { return validarTrazado(trazado) }

// ValidarPunto comprueba un extremo GeoJSON de una solicitud vial.
func ValidarPunto(campo string, punto Punto) error {
	if punto.Type != TipoPunto {
		return campoInvalido(campo+".type", `debe ser "Point"`)
	}
	return validarCoordenadas(campo+".coordinates", punto.Coordinates)
}

func validarTrazado(trazado LineString) error {
	if trazado.Type != TipoLineString {
		return campoInvalido("trazado", `debe ser un "LineString"`)
	}
	if len(trazado.Coordinates) < 2 {
		return campoInvalido("trazado.coordinates", "debe tener al menos 2 posiciones")
	}
	for i, posicion := range trazado.Coordinates {
		if err := validarCoordenadas(fmt.Sprintf("trazado.coordinates[%d]", i), posicion); err != nil {
			return err
		}
	}
	return nil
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
