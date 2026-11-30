package clients

import (
	"regexp"
	"time"

	"github.com/Subete-UD/trip-forge-mid/internal/domain"
)

// idConductorValido valida que el ID de conductor solo contenga caracteres
// alfanuméricos, guiones y guiones bajos, y no sea vacío.
func idConductorValido(id string) bool {
	if id == "" {
		return false
	}
	matched, _ := regexp.MatchString(`^[a-zA-Z0-9_-]+$`, id)
	return matched
}

// trazadoDominio convierte un LineString GeoJSON en un Trazado validado.
func trazadoDominio(t trazadoJSON) (domain.Trazado, error) {
	if t.Type != "LineString" || len(t.Coordinates) < 2 {
		return nil, domain.ErrTrazadoInvalido
	}
	puntos := make([]domain.Punto, 0, len(t.Coordinates))
	for _, posicion := range t.Coordinates {
		if len(posicion) != 2 {
			return nil, domain.ErrTrazadoInvalido
		}
		punto, err := domain.NuevoPunto(posicion[1], posicion[0])
		if err != nil {
			return nil, domain.ErrTrazadoInvalido
		}
		puntos = append(puntos, punto)
	}
	return domain.NuevoTrazado(puntos)
}
