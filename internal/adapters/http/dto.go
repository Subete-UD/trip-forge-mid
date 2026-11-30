package httpapi

import (
	"time"

	"github.com/Subete-UD/trip-forge-mid/internal/app"
	"github.com/Subete-UD/trip-forge-mid/internal/domain"
)

// Los DTO de salida son del transporte: el dominio y los casos de uso no
// llevan etiquetas JSON.

type puntoDTO struct {
	Type        string    `json:"type"`
	Coordinates []float64 `json:"coordinates"`
}

type lugarDTO struct {
	Nombre string   `json:"nombre"`
	Punto  puntoDTO `json:"punto"`
}

type trazadoDTO struct {
	Type        string      `json:"type"`
	Coordinates [][]float64 `json:"coordinates"`
}

type rutaDTO struct {
	ID               string     `json:"id"`
	ConductorID      string     `json:"conductorId"`
	Origen           lugarDTO   `json:"origen"`
	Destino          lugarDTO   `json:"destino"`
	Trazado          trazadoDTO `json:"trazado"`
	Salida           time.Time  `json:"salida"`
	CuposTotales     int        `json:"cuposTotales"`
	CuposDisponibles int        `json:"cuposDisponibles"`
	PrecioTotal      int64      `json:"precioTotal"`
	Estado           string     `json:"estado"`
}

type coincidenciaDTO struct {
	Ruta              rutaDTO `json:"ruta"`
	DistanciaOrigenM  float64 `json:"distanciaOrigenM"`
	DistanciaDestinoM float64 `json:"distanciaDestinoM"`
	Puntaje           float64 `json:"puntaje"`
	PuntajeConductor  float64 `json:"puntajeConductor"`
	Insignia          string  `json:"insignia"`
}

type resultadoBusquedaDTO struct {
	Items  []coincidenciaDTO `json:"items"`
	RadioM float64           `json:"radioM"`
}

type rutaConOcupacionDTO struct {
	Ruta     rutaDTO `json:"ruta"`
	Ocupados int     `json:"ocupados"`
}

type panelDTO struct {
	ConductorID         string                `json:"conductorId"`
	Puntaje             float64               `json:"puntaje"`
	Insignia            string                `json:"insignia"`
	ViajesCompletados   *int                  `json:"viajesCompletados,omitempty"`
	TasaCancelacion     *float64              `json:"tasaCancelacion,omitempty"`
	TotalCalificaciones *int                  `json:"totalCalificaciones,omitempty"`
	Rutas               []rutaConOcupacionDTO `json:"rutas"`
}

func respuestaBusqueda(resultado app.ResultadoBusqueda) resultadoBusquedaDTO {
	items := make([]coincidenciaDTO, 0, len(resultado.Items))
	for _, item := range resultado.Items {
		items = append(items, coincidenciaDTO{
			Ruta:              respuestaRuta(item.Ruta),
			DistanciaOrigenM:  item.DistanciaOrigenM,
			DistanciaDestinoM: item.DistanciaDestinoM,
			Puntaje:           item.Puntaje,
			PuntajeConductor:  item.PuntajeConductor,
			Insignia:          string(item.Insignia),
		})
	}
	return resultadoBusquedaDTO{Items: items, RadioM: resultado.RadioM}
}

func respuestaPanel(panel app.Panel) panelDTO {
	rutas := make([]rutaConOcupacionDTO, 0, len(panel.Rutas))
	for _, ruta := range panel.Rutas {
		rutas = append(rutas, rutaConOcupacionDTO{
			Ruta:     respuestaRuta(ruta.Ruta),
			Ocupados: ruta.Ocupados,
		})
	}
	return panelDTO{
		ConductorID:         panel.ConductorID,
		Puntaje:             panel.Puntaje,
		Insignia:            string(panel.Insignia),
		ViajesCompletados:   panel.ViajesCompletados,
		TasaCancelacion:     panel.TasaCancelacion,
		TotalCalificaciones: panel.TotalCalificaciones,
		Rutas:               rutas,
	}
}

func respuestaRuta(ruta domain.Ruta) rutaDTO {
	return rutaDTO{
		ID:               ruta.ID,
		ConductorID:      ruta.ConductorID,
		Origen:           respuestaLugar(ruta.Origen),
		Destino:          respuestaLugar(ruta.Destino),
		Trazado:          respuestaTrazado(ruta.Trazado),
		Salida:           ruta.Salida.UTC(),
		CuposTotales:     ruta.CuposTotales,
		CuposDisponibles: ruta.CuposDisponibles,
		PrecioTotal:      ruta.PrecioTotal,
		Estado:           string(ruta.Estado),
	}
}

func respuestaLugar(lugar domain.Lugar) lugarDTO {
	return lugarDTO{
		Nombre: lugar.Nombre,
		Punto: puntoDTO{
			Type:        "Point",
			Coordinates: []float64{lugar.Punto.Longitud, lugar.Punto.Latitud},
		},
	}
}

func respuestaTrazado(trazado domain.Trazado) trazadoDTO {
	coordenadas := make([][]float64, 0, len(trazado))
	for _, punto := range trazado {
		coordenadas = append(coordenadas, []float64{punto.Longitud, punto.Latitud})
	}
	return trazadoDTO{Type: "LineString", Coordinates: coordenadas}
}
