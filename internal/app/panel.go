package app

import (
	"context"
	"errors"
	"sort"
)

// Panel consulta primero el perfil, luego todas las rutas del conductor y
// calcula la ocupación. No devuelve un panel parcial: si una dependencia falla,
// el error se traduce en 503.
func (s *Servicio) Panel(ctx context.Context, conductorID string) (Panel, error) {
	reputacion, err := s.reputacion.Puntaje(ctx, conductorID)
	if err != nil {
		if errors.Is(err, ErrPerfilNoEncontrado) {
			return Panel{}, ErrConductorNoEncontrado
		}
		return Panel{}, &ErrorDependencia{Servicio: ServicioReputacion, Err: err}
	}

	encontradas, err := s.rutas.ListarTodas(ctx, FiltroRutas{ConductorID: conductorID})
	if err != nil {
		return Panel{}, &ErrorDependencia{Servicio: ServicioRutas, Err: err}
	}

	// El CRUD ordena por salida ascendente; se repite el orden de forma
	// defensiva para que el contrato no dependa del transporte.
	sort.SliceStable(encontradas, func(i, j int) bool {
		if encontradas[i].Salida.Equal(encontradas[j].Salida) {
			return encontradas[i].ID < encontradas[j].ID
		}
		return encontradas[i].Salida.Before(encontradas[j].Salida)
	})

	rutasConOcupacion := make([]RutaConOcupacion, 0, len(encontradas))
	vistos := make(map[string]struct{}, len(encontradas))
	for _, ruta := range encontradas {
		// El CRUD ya filtra por conductor, pero el MID no confía en que una
		// respuesta paginada no mezcle rutas ajenas ni repita identificadores.
		if ruta.ConductorID != conductorID {
			continue
		}
		if _, repetida := vistos[ruta.ID]; repetida {
			continue
		}
		vistos[ruta.ID] = struct{}{}
		ocupados := ruta.Ocupados()
		if ocupados < 0 {
			ocupados = 0
		}
		rutasConOcupacion = append(rutasConOcupacion, RutaConOcupacion{
			Ruta:     ruta,
			Ocupados: ocupados,
		})
	}

	return Panel{
		ConductorID:         conductorID,
		Puntaje:             reputacion.Puntaje,
		Insignia:            reputacion.Insignia,
		ViajesCompletados:   reputacion.ViajesCompletados,
		TasaCancelacion:     reputacion.TasaCancelacion,
		TotalCalificaciones: reputacion.TotalCalificaciones,
		Rutas:               rutasConOcupacion,
	}, nil
}
