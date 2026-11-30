package rutascrud

import (
	"time"

	"github.com/Subete-UD/trip-forge-mid/internal/domain"
)

type rutaJSON struct {
	ID               string      `json:"id"`
	ConductorID      string      `json:"conductorId"`
	Origen           lugarJSON   `json:"origen"`
	Destino          lugarJSON   `json:"destino"`
	Trazado          trazadoJSON `json:"trazado"`
	Salida           time.Time   `json:"salida"`
	CuposTotales     int         `json:"cuposTotales"`
	CuposDisponibles int         `json:"cuposDisponibles"`
	PrecioTotal      int64       `json:"precioTotal"`
	Estado           string      `json:"estado"`
}

type lugarJSON struct {
	Nombre string    `json:"nombre"`
	Punto  puntoJSON `json:"punto"`
}

type puntoJSON struct {
	Type        string    `json:"type"`
	Coordinates []float64 `json:"coordinates"`
}

type trazadoJSON struct {
	Type        string      `json:"type"`
	Coordinates [][]float64 `json:"coordinates"`
}

func aDominio(r rutaJSON) (domain.Ruta, error) {
	trazado, err := trazadoDominio(r.Trazado)
	if err != nil {
		return domain.Ruta{}, err
	}
	return domain.Ruta{
		ID:               r.ID,
		ConductorID:      r.ConductorID,
		Origen:           lugarDominio(r.Origen),
		Destino:          lugarDominio(r.Destino),
		Trazado:          trazado,
		Salida:           r.Salida,
		CuposTotales:     r.CuposTotales,
		CuposDisponibles: r.CuposDisponibles,
		PrecioTotal:      r.PrecioTotal,
		Estado:           domain.Estado(r.Estado),
	}, nil
}

func lugarDominio(lugar lugarJSON) domain.Lugar {
	destino := domain.Lugar{Nombre: lugar.Nombre}
	if len(lugar.Punto.Coordinates) == 2 {
		if punto, err := domain.NuevoPunto(lugar.Punto.Coordinates[1], lugar.Punto.Coordinates[0]); err == nil {
			destino.Punto = punto
		}
	}
	return destino
}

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
