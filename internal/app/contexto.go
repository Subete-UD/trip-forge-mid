package app

import (
	"context"
	"strings"
)

type claveContexto string

const claveRequestID claveContexto = "request-id"

// ConRequestID devuelve un contexto con el identificador que los adaptadores
// propagan como X-Request-Id. El MID lo usa para continuar la traza que inició
// el gateway.
func ConRequestID(ctx context.Context, id string) context.Context {
	if strings.TrimSpace(id) == "" {
		return ctx
	}
	return context.WithValue(ctx, claveRequestID, id)
}

// RequestIDDe lee el identificador de la solicitud del contexto.
func RequestIDDe(ctx context.Context) string {
	id, _ := ctx.Value(claveRequestID).(string)
	return id
}
