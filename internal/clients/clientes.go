package clients

import (
	"context"
	"time"

	"github.com/Subete-UD/trip-forge-mid/internal/adapters/gateway"
	"github.com/Subete-UD/trip-forge-mid/internal/adapters/rutascrud"
)

const (
	cabeceraRequestID = "X-Request-Id"
	cabeceraSecreto   = "X-Cluster-Secret"
)

var (
	ErrNoDisponible        = gateway.ErrNoDisponible
	ErrCredenciales        = gateway.ErrCredenciales
	ErrPermisoDenegado     = gateway.ErrPermisoDenegado
	ErrRespuestaInesperada = gateway.ErrRespuestaInvalida
)

// Reexportación de tipos y funciones del gateway.
type ProveedorToken = gateway.ProveedorToken
type ClienteBase = gateway.ClienteBase

func NuevoProveedorToken(gatewayURL, clientID, clientSecret string, plazo time.Duration) (*ProveedorToken, error) {
	return gateway.NuevoProveedorToken(gatewayURL, clientID, clientSecret, plazo)
}

// Reexportación del cliente del CRUD.
type ClienteRutas = rutascrud.ClienteRutas
type PaginaRutas = rutascrud.PaginaRutas

func NuevoClienteRutas(baseURL string, plazo time.Duration, secreto, token string) (*ClienteRutas, error) {
	return rutascrud.NuevoClienteRutas(baseURL, plazo, secreto, token)
}

// Helpers de contexto.
func ConRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, "request-id", id)
}

func RequestIDDe(ctx context.Context) string {
	if v := ctx.Value("request-id"); v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}
