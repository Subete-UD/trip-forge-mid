// Package httpapi contains the HTTP bootstrap of the MID service.
package httpapi

import (
	"encoding/json"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
)

func salud(service string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"service": service, "status": "ok"})
	}
}

// router arma un router mínimo de salud para las pruebas del paquete. El
// proceso usa RouterMID.
func router(service string) http.Handler {
	r := chi.NewRouter()
	// requestID va antes de CORS para que las respuestas reales y el preflight
	// lleven X-Request-Id; CORS responde el preflight antes de chi.
	r.Use(requestID)
	r.Use(cors)
	r.Get("/health", salud(service))
	return r
}

func direccion(defecto string) string {
	if addr := os.Getenv("HTTP_ADDR"); addr != "" {
		return addr
	}
	return defecto
}
