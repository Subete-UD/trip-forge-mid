package reputacion

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"time"

	"github.com/Subete-UD/trip-forge-mid/internal/adapters/gateway"
	"github.com/Subete-UD/trip-forge-mid/internal/app"
	"github.com/Subete-UD/trip-forge-mid/internal/domain"
)

// ClienteReputacion consulta GET /perfiles/{id}/puntaje.
type ClienteReputacion struct {
	base *gateway.ClienteBase
}

// NuevoClienteReputacion construye el cliente de reputación. secreto es el
// valor de GATEWAY_SECRET y token el token de servicio opcional.
func NuevoClienteReputacion(baseURL string, plazo time.Duration, secreto, token string) (*ClienteReputacion, error) {
	base, err := gateway.NuevoClienteBase("reputación", baseURL, plazo, secreto, token)
	if err != nil {
		return nil, err
	}
	return &ClienteReputacion{base: base}, nil
}

// UsarProveedorToken reemplaza el token estático por un proveedor dinámico.
func (c *ClienteReputacion) UsarProveedorToken(proveedor *gateway.ProveedorToken) {
	c.base.UsarProveedorToken(proveedor)
}

type respuestaPuntaje struct {
	Puntaje             *float64 `json:"puntaje"`
	Insignia            *string  `json:"insignia"`
	ViajesCompletados   *int     `json:"viajesCompletados"`
	TasaCancelacion     *float64 `json:"tasaCancelacion"`
	TotalCalificaciones *int     `json:"totalCalificaciones"`
}

// Puntaje consulta la reputación de un conductor.
func (c *ClienteReputacion) Puntaje(ctx context.Context, conductorID string) (domain.Reputacion, error) {
	// Un identificador fuera del patrón no puede existir en reputación: no se consulta y la
	// búsqueda omite esa ruta, igual que ante un 404, en vez de responder 503 a todas.
	if !domain.IDConductorValido(conductorID) {
		return domain.Reputacion{}, fmt.Errorf("%w: identificador de conductor inválido", app.ErrPerfilNoEncontrado)
	}
	var respuesta respuestaPuntaje
	consulta := url.Values{}
	estado, err := c.base.Obtener(ctx, "/perfiles/"+conductorID+"/puntaje", consulta, &respuesta)
	if err != nil {
		return domain.Reputacion{}, err
	}
	switch {
	case estado == 404:
		return domain.Reputacion{}, fmt.Errorf("%w: %s", app.ErrPerfilNoEncontrado, conductorID)
	case estado == 400:
		return domain.Reputacion{}, fmt.Errorf("%w: reputación respondió 400", gateway.ErrRespuestaInvalida)
	case estado != 200:
		return domain.Reputacion{}, fmt.Errorf("%w: reputación respondió %d", gateway.ErrNoDisponible, estado)
	}
	return validarPuntaje(respuesta)
}

func validarPuntaje(respuesta respuestaPuntaje) (domain.Reputacion, error) {
	if respuesta.Puntaje == nil || !enRango(*respuesta.Puntaje, 0, 5) {
		return domain.Reputacion{}, fmt.Errorf("%w: reputación devolvió un puntaje inválido", gateway.ErrNoDisponible)
	}
	if respuesta.Insignia == nil || !domain.Insignia(*respuesta.Insignia).Valida() {
		return domain.Reputacion{}, fmt.Errorf("%w: reputación devolvió una insignia inválida", gateway.ErrNoDisponible)
	}
	if respuesta.ViajesCompletados != nil && *respuesta.ViajesCompletados < 0 {
		return domain.Reputacion{}, fmt.Errorf("%w: reputación devolvió viajesCompletados inválido", gateway.ErrNoDisponible)
	}
	if respuesta.TotalCalificaciones != nil && *respuesta.TotalCalificaciones < 0 {
		return domain.Reputacion{}, fmt.Errorf("%w: reputación devolvió totalCalificaciones inválido", gateway.ErrNoDisponible)
	}
	if respuesta.TasaCancelacion != nil &&
		(!esFinito(*respuesta.TasaCancelacion) || *respuesta.TasaCancelacion < 0 || *respuesta.TasaCancelacion > 1) {
		return domain.Reputacion{}, fmt.Errorf("%w: reputación devolvió tasaCancelacion inválida", gateway.ErrNoDisponible)
	}
	return domain.Reputacion{
		Puntaje:             *respuesta.Puntaje,
		Insignia:            domain.Insignia(*respuesta.Insignia),
		ViajesCompletados:   respuesta.ViajesCompletados,
		TasaCancelacion:     respuesta.TasaCancelacion,
		TotalCalificaciones: respuesta.TotalCalificaciones,
	}, nil
}

func enRango(valor, minimo, maximo float64) bool {
	return esFinito(valor) && valor >= minimo && valor <= maximo
}

func esFinito(valor float64) bool {
	return !math.IsNaN(valor) && !math.IsInf(valor, 0)
}
