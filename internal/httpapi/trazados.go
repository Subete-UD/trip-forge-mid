package httpapi

import (
	"errors"
	"log"
	"net/http"

	"github.com/Subete-UD/trip-forge-mid/internal/app"
	"github.com/Subete-UD/trip-forge-mid/internal/domain"
	"github.com/Subete-UD/trip-forge-mid/internal/rutas"
)

type solicitudTrazado struct {
	Origen  rutas.Punto `json:"origen"`
	Destino rutas.Punto `json:"destino"`
}

func generarTrazado(generador *app.GeneradorTrazado) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var solicitud solicitudTrazado
		if err := decodificar(w, r, &solicitud); err != nil {
			responderErrorMID(w, r, err, "")
			return
		}
		if err := rutas.ValidarPunto("origen", solicitud.Origen); err != nil {
			responderErrorMID(w, r, err, "")
			return
		}
		if err := rutas.ValidarPunto("destino", solicitud.Destino); err != nil {
			responderErrorMID(w, r, err, "")
			return
		}
		if generador == nil {
			responderVialNoDisponible(w, r)
			return
		}
		origen, _ := domain.NuevoPunto(solicitud.Origen.Coordinates[1], solicitud.Origen.Coordinates[0])
		destino, _ := domain.NuevoPunto(solicitud.Destino.Coordinates[1], solicitud.Destino.Coordinates[0])
		trazado, err := generador.Generar(contextoDependencias(r), origen, destino)
		if errors.Is(err, app.ErrSinRutaVial) {
			responderJSON(w, http.StatusUnprocessableEntity, errorRespuesta{Codigo: "ruta_vial_no_encontrada", Mensaje: "No se encontró un trayecto vial entre origen y destino", Detalle: map[string]any{}})
			return
		}
		if err != nil {
			responderVialNoDisponible(w, r)
			return
		}
		responderJSON(w, http.StatusOK, respuestaTrazado(trazado))
	}
}

func responderVialNoDisponible(w http.ResponseWriter, r *http.Request) {
	log.Printf("dependencia no disponible servicio=openrouteservice metodo=%s ruta=%s request_id=%s", r.Method, r.URL.Path, requestIDDe(r.Context()))
	responderJSON(w, http.StatusServiceUnavailable, errorRespuesta{Codigo: codigoDependenciaNoDisponible, Mensaje: "El proveedor vial no está disponible", Detalle: map[string]any{"servicio": "openrouteservice"}})
}
