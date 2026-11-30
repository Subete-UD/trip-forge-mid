package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func solicitar(manejador http.Handler, metodo, ruta, cuerpo, tipoContenido, requestID string) *httptest.ResponseRecorder {
	peticion := httptest.NewRequest(metodo, ruta, strings.NewReader(cuerpo))
	if tipoContenido != "" {
		peticion.Header.Set("Content-Type", tipoContenido)
	}
	if requestID != "" {
		peticion.Header.Set("X-Request-Id", requestID)
	}
	grabador := httptest.NewRecorder()
	manejador.ServeHTTP(grabador, peticion)
	return grabador
}

func decodificarError(t *testing.T, grabador *httptest.ResponseRecorder) (errorRespuesta, map[string]any) {
	t.Helper()
	var crudo map[string]json.RawMessage
	if err := json.Unmarshal(grabador.Body.Bytes(), &crudo); err != nil {
		t.Fatalf("el error no es JSON: %v (%s)", err, grabador.Body.String())
	}
	for _, clave := range []string{"codigo", "mensaje", "detalle"} {
		if _, existe := crudo[clave]; !existe {
			t.Fatalf("la respuesta de error no incluye %q: %s", clave, grabador.Body.String())
		}
	}
	var respuesta errorRespuesta
	if err := json.Unmarshal(grabador.Body.Bytes(), &respuesta); err != nil {
		t.Fatalf("decodificar la respuesta de error: %v", err)
	}
	var detalle map[string]any
	if err := json.Unmarshal(crudo["detalle"], &detalle); err != nil {
		t.Fatalf("detalle no es un objeto: %v", err)
	}
	return respuesta, detalle
}
