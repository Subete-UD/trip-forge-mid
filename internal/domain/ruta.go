package domain

import (
	"time"
)

// Estado es la disponibilidad publicada de una ruta.
type Estado string

const (
	// Abierta indica que la ruta acepta reservas.
	Abierta Estado = "abierta"
	// Llena indica que no quedan cupos disponibles.
	Llena Estado = "llena"
	// Cerrada indica que el conductor dejó de ofrecer la ruta.
	Cerrada Estado = "cerrada"
)

// Trazado es la línea que sigue una ruta. Ya está separado en puntos con
// latitud y longitud, sin las etiquetas JSON del CRUD.
type Trazado []Punto

// NuevoTrazado valida un trazado y lo devuelve listo para proyectar. Un
// LineString necesita al menos dos posiciones válidas.
func NuevoTrazado(puntos []Punto) (Trazado, error) {
	if len(puntos) < 2 {
		return nil, ErrTrazadoInvalido
	}
	for _, punto := range puntos {
		if !punto.Valido() {
			return nil, ErrTrazadoInvalido
		}
	}
	copia := make(Trazado, len(puntos))
	copy(copia, puntos)
	return copia, nil
}

// Lugar es un extremo de la ruta con un nombre legible y su punto.
type Lugar struct {
	Nombre string
	Punto  Punto
}

// Ruta es la vista de solo lectura que el MID necesita del CRUD. Es un tipo
// propio: el formato del CRUD termina en su adaptador.
type Ruta struct {
	ID               string
	ConductorID      string
	Origen           Lugar
	Destino          Lugar
	Trazado          Trazado
	Salida           time.Time
	CuposTotales     int
	CuposDisponibles int
	PrecioTotal      int64
	Estado           Estado
}

// Ocupados devuelve los cupos comprometidos de la ruta.
func (r Ruta) Ocupados() int {
	return r.CuposTotales - r.CuposDisponibles
}
