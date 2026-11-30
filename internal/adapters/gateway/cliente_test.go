package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Subete-UD/trip-forge-mid/internal/app"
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

// El identificador de la solicitud lo guarda la capa HTTP con app.ConRequestID y el
// cliente base debe leerlo con la misma clave: antes usaba otra y nunca llegaba.
func TestClienteBasePropagaElRequestIDQueGuardaApp(t *testing.T) {
	var recibido string
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recibido = r.Header.Get("X-Request-Id")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer servidor.Close()

	ctx := app.ConRequestID(context.Background(), "req-traza-1")
	if _, err := clienteBaseDePrueba(t, servidor).Obtener(ctx, "/ruta", nil, nil); err != nil {
		t.Fatal(err)
	}
	if recibido != "req-traza-1" {
		t.Fatalf("X-Request-Id recibido = %q, se esperaba %q", recibido, "req-traza-1")
	}
}

// Una página de 100 rutas con trazados largos pesa megabytes: el tope del
// cliente base es de 4 MiB, no de 1.
func TestClienteBaseLeeUnaRespuestaGrandeSinTruncarla(t *testing.T) {
	relleno := strings.Repeat("x", 2_500_000)
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"relleno":"` + relleno + `"}`))
	}))
	defer servidor.Close()

	var objetivo struct {
		Relleno string `json:"relleno"`
	}
	estado, err := clienteBaseDePrueba(t, servidor).Obtener(context.Background(), "/ruta", nil, &objetivo)
	if err != nil || estado != http.StatusOK || len(objetivo.Relleno) != len(relleno) {
		t.Fatalf("estado=%d err=%v largo=%d, se esperaba %d", estado, err, len(objetivo.Relleno), len(relleno))
	}
}

func TestClienteBaseRechazaUnaRespuestaDeMasDeCuatroMiB(t *testing.T) {
	relleno := strings.Repeat("x", MaxRespuesta+10)
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"relleno":"` + relleno + `"}`))
	}))
	defer servidor.Close()

	var objetivo struct {
		Relleno string `json:"relleno"`
	}
	_, err := clienteBaseDePrueba(t, servidor).Obtener(context.Background(), "/ruta", nil, &objetivo)
	if !errors.Is(err, ErrRespuestaInvalida) {
		t.Fatalf("err = %v, se esperaba ErrRespuestaInvalida por superar el tope", err)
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
