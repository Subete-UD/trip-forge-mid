package clients

import (
	"time"

	"github.com/Subete-UD/trip-forge-mid/internal/adapters/reputacion"
)

// Reexportación del cliente de reputación.
type ClienteReputacion = reputacion.ClienteReputacion

func NuevoClienteReputacion(baseURL string, plazo time.Duration, secreto, token string) (*ClienteReputacion, error) {
	return reputacion.NuevoClienteReputacion(baseURL, plazo, secreto, token)
}
