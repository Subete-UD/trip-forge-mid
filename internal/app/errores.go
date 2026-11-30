package app

import "errors"

const (
	// ServicioRutas identifica al CRUD en detalle.servicio de un 503.
	ServicioRutas = "rutas-crud"
	// ServicioReputacion identifica a Pasajeros y reputación.
	ServicioReputacion = "reputacion"
)

var (
	// ErrConductorNoEncontrado indica que el panel se pidió para un perfil
	// inexistente.
	ErrConductorNoEncontrado = errors.New("el perfil del conductor no existe")
	// ErrPerfilNoEncontrado lo envuelve el adaptador de reputación ante un 404.
	ErrPerfilNoEncontrado = errors.New("el perfil no existe")
	// ErrSinRutaVial indica que el proveedor no encontró un trayecto entre dos
	// puntos.
	ErrSinRutaVial = errors.New("no existe un trayecto vial entre los puntos")
)

// ErrorDependencia indica que una dependencia necesaria para calcular la
// respuesta no está disponible. El transporte lo traduce a 503 con
// detalle.servicio.
type ErrorDependencia struct {
	Servicio string
	Err      error
}

// Error implementa la interfaz error.
func (e *ErrorDependencia) Error() string {
	return "dependencia " + e.Servicio + " no disponible: " + e.Err.Error()
}

// Unwrap permite inspeccionar la causa con errors.Is.
func (e *ErrorDependencia) Unwrap() error {
	return e.Err
}
