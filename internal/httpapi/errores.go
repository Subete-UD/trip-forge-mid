package httpapi

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/Subete-UD/trip-forge-mid/internal/rutas"
)

const (
	codigoSolicitudInvalida = "solicitud_invalida"
	codigoNoEncontrada      = "no_encontrada"
	codigoSinCupos          = "sin_cupos"
	codigoCuposExcedidos    = "cupos_excedidos"
	codigoRutaCerrada       = "ruta_cerrada"
	codigoNoAutorizado      = "no_autorizado"
	codigoReservasActivas   = "reservas_activas"
	codigoErrorInterno      = "error_interno"
)

// errorRespuesta es la forma común de error del clúster. "detalle" siempre se
// serializa, aunque quede vacío.
type errorRespuesta struct {
	Codigo  string         `json:"codigo"`
	Mensaje string         `json:"mensaje"`
	Detalle map[string]any `json:"detalle"`
}

func responderJSON(w http.ResponseWriter, estado int, cuerpo any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(estado)
	if err := json.NewEncoder(w).Encode(cuerpo); err != nil {
		log.Printf("escribir la respuesta: %v", err)
	}
}

func mensajeDeValidacion(err *rutas.ErrorValidacion) string {
	if err.Campo == "" {
		return err.Motivo
	}
	return err.Campo + " " + err.Motivo
}
