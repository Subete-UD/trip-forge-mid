package app

import (
	"context"
	"time"

	"github.com/Subete-UD/trip-forge-mid/internal/domain"
)

// FiltroRutas reproduce los filtros de GET /rutas del CRUD. Las fechas se
// envían en UTC.
type FiltroRutas struct {
	ConductorID string
	Estado      domain.Estado
	Desde       *time.Time
	Hasta       *time.Time
	Limit       int
	Offset      int
}

// BuscadorRutas es la consulta paginada de rutas al CRUD.
type BuscadorRutas interface {
	ListarTodas(ctx context.Context, filtros FiltroRutas) ([]domain.Ruta, error)
}

// ConsultorReputacion devuelve el puntaje y la insignia de un conductor.
type ConsultorReputacion interface {
	Puntaje(ctx context.Context, conductorID string) (domain.Reputacion, error)
}

// ProveedorVial produce un trazado entre dos puntos.
type ProveedorVial interface {
	Generar(ctx context.Context, origen, destino domain.Punto) (domain.Trazado, error)
}
