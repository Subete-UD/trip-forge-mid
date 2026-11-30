package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func clienteBaseDePrueba(t *testing.T, servidor *httptest.Server) *ClienteBase {
	t.Helper()
	cliente, err := NuevoClienteBase("prueba", servidor.URL, time.Second, "", "")
	if err != nil {
		t.Fatalf("cliente base: %v", err)
	}
	return cliente
}

func TestClienteBaseReintentaUn5xxYLuegoResponde200(t *testing.T) {
	var llamadas atomic.Int32
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if llamadas.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer servidor.Close()

	var objetivo struct {
		OK bool `json:"ok"`
	}
	estado, err := clienteBaseDePrueba(t, servidor).Obtener(context.Background(), "/ruta", nil, &objetivo)
	if err != nil || estado != http.StatusOK || !objetivo.OK {
		t.Fatalf("estado=%d err=%v objetivo=%+v", estado, err, objetivo)
	}
	if llamadas.Load() != 2 {
		t.Fatalf("llamadas = %d, se esperaba el reintento único", llamadas.Load())
	}
}

func TestClienteBaseDos5xxDanNoDisponible(t *testing.T) {
	var llamadas atomic.Int32
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		llamadas.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer servidor.Close()

	_, err := clienteBaseDePrueba(t, servidor).Obtener(context.Background(), "/ruta", nil, nil)
	if !errors.Is(err, ErrNoDisponible) {
		t.Fatalf("err = %v, se esperaba ErrNoDisponible", err)
	}
	if llamadas.Load() != 2 {
		t.Fatalf("llamadas = %d, se esperaba como máximo un reintento", llamadas.Load())
	}
}

func TestClienteBase403NoReintenta(t *testing.T) {
	var llamadas atomic.Int32
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		llamadas.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer servidor.Close()

	_, err := clienteBaseDePrueba(t, servidor).Obtener(context.Background(), "/ruta", nil, nil)
	if !errors.Is(err, ErrPermisoDenegado) {
		t.Fatalf("err = %v, se esperaba ErrPermisoDenegado", err)
	}
	if llamadas.Load() != 1 {
		t.Fatalf("llamadas = %d, un 403 nunca se reintenta", llamadas.Load())
	}
}

// El plazo del cliente es el total de la consulta, reintento incluido: un vecino que no responde
// no puede costar dos plazos completos más la pausa.
func TestClienteBaseElReintentoCabeEnElPlazoTotal(t *testing.T) {
	liberar := make(chan struct{})
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-liberar:
		case <-r.Context().Done():
		}
	}))
	defer servidor.Close()
	defer close(liberar)

	cliente, err := NuevoClienteBase("prueba", servidor.URL, 200*time.Millisecond, "", "")
	if err != nil {
		t.Fatal(err)
	}
	inicio := time.Now()
	_, err = cliente.Obtener(context.Background(), "/ruta", nil, nil)
	if !errors.Is(err, ErrNoDisponible) {
		t.Fatalf("err = %v, se esperaba ErrNoDisponible", err)
	}
	if transcurrido := time.Since(inicio); transcurrido > 350*time.Millisecond {
		t.Fatalf("la consulta tardó %v con un plazo de 200ms: el reintento no cabe en el plazo total", transcurrido)
	}
}

// Si la solicitud se cancela mientras se espera para reintentar, se termina ya: no se duerme
// una pausa que ya no sirve ni se lanza otra petición.
func TestClienteBaseNoReintentaSiElContextoSeCancelaDuranteLaPausa(t *testing.T) {
	ctx, cancelar := context.WithCancel(context.Background())
	var llamadas atomic.Int32
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		llamadas.Add(1)
		cancelar() // la solicitud original se cancela justo cuando el vecino responde 503
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer servidor.Close()

	inicio := time.Now()
	_, err := clienteBaseDePrueba(t, servidor).Obtener(ctx, "/ruta", nil, nil)
	if !errors.Is(err, ErrNoDisponible) {
		t.Fatalf("err = %v, se esperaba ErrNoDisponible", err)
	}
	if llamadas.Load() != 1 {
		t.Fatalf("llamadas = %d, no debía reintentarse con el contexto cancelado", llamadas.Load())
	}
	if transcurrido := time.Since(inicio); transcurrido > 90*time.Millisecond {
		t.Fatalf("tardó %v: se durmió la pausa de reintento con el contexto ya cancelado", transcurrido)
	}
}
