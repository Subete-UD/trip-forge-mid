package app

import (
	"context"
	"errors"

	"github.com/Subete-UD/trip-forge-mid/internal/domain"
)

// GeneradorTrazado es el caso de uso de POST /interno/trazados. Solo conoce el
// puerto ProveedorVial.
type GeneradorTrazado struct {
	proveedor ProveedorVial
}

// NuevoGeneradorTrazado valida que exista el proveedor vial.
func NuevoGeneradorTrazado(proveedor ProveedorVial) (*GeneradorTrazado, error) {
	if proveedor == nil {
		return nil, errors.New("app: falta el proveedor vial")
	}
	return &GeneradorTrazado{proveedor: proveedor}, nil
}

// Generar pide el trazado al proveedor y lo valida antes de devolverlo.
func (g *GeneradorTrazado) Generar(ctx context.Context, origen, destino domain.Punto) (domain.Trazado, error) {
	trazado, err := g.proveedor.Generar(ctx, origen, destino)
	if err != nil {
		return nil, err
	}
	return domain.NuevoTrazado(trazado)
}
