package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Subete-UD/trip-forge-mid/internal/rutas"
)

func TestMIDGeneracionValidaEntradaYMapeaProveedor(t *testing.T) {
	var llamadas int
	proveedor := generadorFalso{generar: func(context.Context, rutas.Punto, rutas.Punto) (rutas.LineString, error) {
		llamadas++
		return rutas.LineString{}, errors.New("falló")
	}}
	manejador := RouterMID(nil, proveedor)
	for _, caso := range []struct {
		cuerpo string
		estado int
	}{
		{`{"origen":{"type":"Point","coordinates":[-190,4]},"destino":{"type":"Point","coordinates":[-74,4]}}`, 400},
		{`{"origen":{"type":"Point","coordinates":[-74,4]},"destino":{"type":"Point","coordinates":[-74,5]}}`, 503},
	} {
		peticion := httptest.NewRequest(http.MethodPost, "/interno/trazados", strings.NewReader(caso.cuerpo))
		peticion.Header.Set("Content-Type", "application/json")
		respuesta := httptest.NewRecorder()
		manejador.ServeHTTP(respuesta, peticion)
		if respuesta.Code != caso.estado {
			t.Fatalf("estado=%d, esperado=%d", respuesta.Code, caso.estado)
		}
	}
	if llamadas != 1 {
		t.Fatalf("llamadas al proveedor=%d", llamadas)
	}
}

type generadorFalso struct {
	generar func(context.Context, rutas.Punto, rutas.Punto) (rutas.LineString, error)
}

func (g generadorFalso) Generar(ctx context.Context, o, d rutas.Punto) (rutas.LineString, error) {
	return g.generar(ctx, o, d)
}
