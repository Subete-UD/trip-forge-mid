package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestRouterMIDPermiteSwagger comprueba que el router del MID conecta el
// middleware CORS. Las reglas del middleware se prueban en cors_test.go.
func TestRouterMIDPermiteSwagger(t *testing.T) {
	t.Setenv("CORS_ORIGINS", "http://127.0.0.1:8090")
	manejador := router("rutas-mid")

	preflight := httptest.NewRequest(http.MethodOptions, "/health", nil)
	preflight.Header.Set("Origin", "http://127.0.0.1:8090")
	preflight.Header.Set("Access-Control-Request-Method", http.MethodGet)
	respuesta := httptest.NewRecorder()
	manejador.ServeHTTP(respuesta, preflight)
	if respuesta.Code != http.StatusNoContent || respuesta.Header().Get("Access-Control-Allow-Origin") != "http://127.0.0.1:8090" {
		t.Fatalf("preflight: estado=%d origen=%q", respuesta.Code, respuesta.Header().Get("Access-Control-Allow-Origin"))
	}
	if respuesta.Header().Get("X-Request-Id") == "" {
		t.Fatal("el preflight debe llevar X-Request-Id")
	}

	consulta := httptest.NewRequest(http.MethodGet, "/health", nil)
	consulta.Header.Set("Origin", "http://127.0.0.1:8090")
	respuesta = httptest.NewRecorder()
	manejador.ServeHTTP(respuesta, consulta)
	if respuesta.Code != http.StatusOK || respuesta.Header().Get("Access-Control-Allow-Origin") != "http://127.0.0.1:8090" {
		t.Fatalf("GET: estado=%d origen=%q", respuesta.Code, respuesta.Header().Get("Access-Control-Allow-Origin"))
	}
	if respuesta.Header().Get("X-Request-Id") == "" {
		t.Fatal("la respuesta debe llevar X-Request-Id")
	}
}
