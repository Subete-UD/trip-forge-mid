package ors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Subete-UD/trip-forge-mid/internal/adapters/gateway"
	"github.com/Subete-UD/trip-forge-mid/internal/app"
	"github.com/Subete-UD/trip-forge-mid/internal/domain"
)

func TestORSReintentoCacheYCabeceras(t *testing.T) {
	var llamadas atomic.Int32
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/directions/driving-car/geojson" || r.Header.Get("Authorization") != "clave-de-prueba" || r.Method != http.MethodPost {
			t.Errorf("petición vial inesperada: %s %s", r.Method, r.URL.Path)
		}
		if llamadas.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		fmt.Fprint(w, `{"type":"FeatureCollection","features":[{"geometry":{"type":"LineString","coordinates":[[-74.06,4.64],[-74.05,4.66],[-74.04,4.70]]}}]}`)
	}))
	defer servidor.Close()
	cliente, err := NuevoClienteORS(servidor.URL, "clave-de-prueba", "driving-car", time.Second, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	origen := domain.Punto{Latitud: 4.64, Longitud: -74.06}
	destino := domain.Punto{Latitud: 4.70, Longitud: -74.04}
	trazado, err := cliente.Generar(context.Background(), origen, destino)
	if err != nil || len(trazado) != 3 {
		t.Fatalf("trazado=%+v, err=%v", trazado, err)
	}
	trazado[0].Longitud = 0
	servidor.Close() // La caché debe servir el trazado aunque el proveedor caiga.
	cacheado, err := cliente.Generar(context.Background(), origen, destino)
	if err != nil || cacheado[0].Longitud != -74.06 || llamadas.Load() != 2 {
		t.Fatalf("caché o copia incorrecta: %+v, llamadas=%d, err=%v", cacheado, llamadas.Load(), err)
	}
}

func TestORSSinTrayectoYDegradacion(t *testing.T) {
	origen := domain.Punto{Latitud: 4.64, Longitud: -74.06}
	destino := domain.Punto{Latitud: 4.70, Longitud: -74.04}
	for _, caso := range []struct {
		nombre   string
		estado   int
		esperado error
		llamadas int
	}{
		{"sin trayecto", 422, app.ErrSinRutaVial, 1},
		{"solicitud rechazada", 400, gateway.ErrNoDisponible, 1},
		{"clave inválida", 401, gateway.ErrNoDisponible, 1},
		{"proveedor caído", 503, gateway.ErrNoDisponible, 2},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			var llamadas atomic.Int32
			servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { llamadas.Add(1); w.WriteHeader(caso.estado) }))
			defer servidor.Close()
			cliente, err := NuevoClienteORS(servidor.URL, "clave", "driving-car", time.Second, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			_, err = cliente.Generar(context.Background(), origen, destino)
			if !errors.Is(err, caso.esperado) || int(llamadas.Load()) != caso.llamadas {
				t.Fatalf("err=%v, llamadas=%d", err, llamadas.Load())
			}
		})
	}
}

func TestORSRespetaContextoYClaveAusente(t *testing.T) {
	origen := domain.Punto{Latitud: 4.64, Longitud: -74.06}
	destino := domain.Punto{Latitud: 4.70, Longitud: -74.04}
	cliente, err := NuevoClienteORS("https://api.openrouteservice.org", "", "driving-car", time.Second, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	_, err = cliente.Generar(context.Background(), origen, destino)
	if !errors.Is(err, gateway.ErrNoDisponible) {
		t.Fatalf("sin clave: %v", err)
	}
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer servidor.Close()
	cliente, err = NuevoClienteORS(servidor.URL, "clave", "driving-car", 30*time.Millisecond, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	_, err = cliente.Generar(context.Background(), origen, destino)
	if !errors.Is(err, gateway.ErrNoDisponible) {
		t.Fatalf("plazo: %v", err)
	}
}

// Una respuesta real de openrouteservice trae instrucciones, segmentos y cientos
// de puntos: pesa decenas de KB, no unos pocos bytes.
func TestORSAceptaUnaRespuestaRealista(t *testing.T) {
	const puntos = 2000
	coordenadas := make([][]float64, puntos)
	for i := range coordenadas {
		coordenadas[i] = []float64{-74.06 + float64(i)*0.00001, 4.64 + float64(i)*0.00003}
	}
	cuerpo, err := json.Marshal(map[string]any{
		"type": "FeatureCollection",
		"features": []any{map[string]any{
			"properties": map[string]any{"segments": []any{map[string]any{
				"steps": strings.Repeat(`{"instruction":"Gire a la derecha y continúe 200 m"},`, 300) + "{}",
			}}},
			"geometry": map[string]any{"type": "LineString", "coordinates": coordenadas},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(cuerpo) < 50_000 {
		t.Fatalf("la respuesta de prueba pesa %d bytes, se quería una realista de al menos 50 KB", len(cuerpo))
	}
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(cuerpo)
	}))
	defer servidor.Close()
	cliente, err := NuevoClienteORS(servidor.URL, "clave-de-prueba", "driving-car", time.Second, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	trazado, err := cliente.Generar(context.Background(), domain.Punto{Latitud: 4.64, Longitud: -74.06}, domain.Punto{Latitud: 4.70, Longitud: -74.04})
	if err != nil || len(trazado) != puntos {
		t.Fatalf("puntos=%d err=%v, se esperaban %d puntos", len(trazado), err, puntos)
	}
}

func TestORSRechazaUnaRespuestaDeMasDeCuatroMiB(t *testing.T) {
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"type":"FeatureCollection","relleno":"` + strings.Repeat("x", gateway.MaxRespuesta+10) + `","features":[]}`))
	}))
	defer servidor.Close()
	cliente, err := NuevoClienteORS(servidor.URL, "clave-de-prueba", "driving-car", 5*time.Second, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	_, err = cliente.Generar(context.Background(), domain.Punto{Latitud: 4.64, Longitud: -74.06}, domain.Punto{Latitud: 4.70, Longitud: -74.04})
	if !errors.Is(err, gateway.ErrNoDisponible) {
		t.Fatalf("err = %v, se esperaba ErrNoDisponible por superar el tope", err)
	}
}
