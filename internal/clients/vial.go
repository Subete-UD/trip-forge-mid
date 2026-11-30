package clients

import (
	"time"

	"github.com/Subete-UD/trip-forge-mid/internal/adapters/ors"
)

// Reexportación del cliente de openrouteservice.
type ClienteORS = ors.ClienteORS

func NuevoClienteORS(baseURL, clave, perfil string, plazo, ttl time.Duration) (*ClienteORS, error) {
	return ors.NuevoClienteORS(baseURL, clave, perfil, plazo, ttl)
}
