package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// pasarelaSimulada hace de gateway y de dependencia a la vez: responde
// /token con un JWT de mentira y /perfiles/... según el token recibido.
type pasarelaSimulada struct {
	servidor *httptest.Server

	mu              sync.Mutex
	tokens          []string
	consultas       []string
	peticionesAuth  []string
	nuevaCredencial atomic.Int32
}

func nuevaPasarela(t *testing.T, manejador http.HandlerFunc) *pasarelaSimulada {
	t.Helper()
	p := &pasarelaSimulada{}
	p.servidor = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			autorizacion := "Bearer jwt-" + r.FormValue("client_id") + "-" + strconv.Itoa(int(p.nuevaCredencial.Add(1)))
			p.mu.Lock()
			p.tokens = append(p.tokens, autorizacion)
			p.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"` + trimBearer(autorizacion) + `","token_type":"Bearer","expires_in":3600}`))
			return
		}
		p.mu.Lock()
		p.consultas = append(p.consultas, r.URL.Path)
		p.peticionesAuth = append(p.peticionesAuth, r.Header.Get("Authorization"))
		p.mu.Unlock()
		manejador(w, r)
	}))
	t.Cleanup(p.servidor.Close)
	return p
}

func trimBearer(valor string) string {
	if len(valor) > 7 && valor[:7] == "Bearer " {
		return valor[7:]
	}
	return valor
}

func proveedorDePrueba(t *testing.T, gateway string) *ProveedorToken {
	t.Helper()
	proveedor, err := NuevoProveedorToken(gateway, "mid-rutas", "secreto-prueba", time.Second)
	if err != nil {
		t.Fatalf("construir el proveedor: %v", err)
	}
	return proveedor
}

func puntajeOK(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"puntaje":4.2,"insignia":"regular"}`))
}

func TestProveedorTokenCacheaEntreLlamadas(t *testing.T) {
	pasarela := nuevaPasarela(t, puntajeOK)
	proveedor := proveedorDePrueba(t, pasarela.servidor.URL)
	cliente, err := NuevoClienteBase("reputación", pasarela.servidor.URL, time.Second, "", "")
	if err != nil {
		t.Fatalf("construir el cliente: %v", err)
	}
	cliente.UsarProveedorToken(proveedor)

	for i := 0; i < 3; i++ {
		var respuesta any
		if _, err := cliente.Obtener(context.Background(), "/perfiles/usr-12/puntaje", nil, &respuesta); err != nil {
			t.Fatalf("consultar %d: %v", i, err)
		}
	}
	pasarela.mu.Lock()
	defer pasarela.mu.Unlock()
	if len(pasarela.tokens) != 1 {
		t.Fatalf("peticiones a /token = %d, se esperaba 1", len(pasarela.tokens))
	}
	if len(pasarela.peticionesAuth) != 3 || pasarela.peticionesAuth[0] != "Bearer jwt-mid-rutas-1" {
		t.Fatalf("Authorization = %v", pasarela.peticionesAuth)
	}
}

func TestProveedorTokenRenuevaYReintentaUnaVezTras401(t *testing.T) {
	var rechazados atomic.Int32
	pasarela := nuevaPasarela(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer jwt-mid-rutas-1" {
			rechazados.Add(1)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		puntajeOK(w, r)
	})
	proveedor := proveedorDePrueba(t, pasarela.servidor.URL)
	cliente, err := NuevoClienteBase("reputación", pasarela.servidor.URL, time.Second, "", "")
	if err != nil {
		t.Fatalf("construir el cliente: %v", err)
	}
	cliente.UsarProveedorToken(proveedor)

	var respuesta any
	if _, err := cliente.Obtener(context.Background(), "/perfiles/usr-12/puntaje", nil, &respuesta); err != nil {
		t.Fatalf("consultar: %v", err)
	}
	pasarela.mu.Lock()
	defer pasarela.mu.Unlock()
	if len(pasarela.tokens) != 2 {
		t.Fatalf("peticiones a /token = %d, se esperaba 2 (inicial + renovación)", len(pasarela.tokens))
	}
	if len(pasarela.peticionesAuth) != 2 ||
		pasarela.peticionesAuth[0] != "Bearer jwt-mid-rutas-1" ||
		pasarela.peticionesAuth[1] != "Bearer jwt-mid-rutas-2" {
		t.Fatalf("Authorization = %v", pasarela.peticionesAuth)
	}
}

func TestProveedorToken401PersistenteEsErrCredenciales(t *testing.T) {
	var peticiones atomic.Int32
	pasarela := nuevaPasarela(t, func(w http.ResponseWriter, r *http.Request) {
		peticiones.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	})
	proveedor := proveedorDePrueba(t, pasarela.servidor.URL)
	cliente, err := NuevoClienteBase("reputación", pasarela.servidor.URL, time.Second, "", "")
	if err != nil {
		t.Fatalf("construir el cliente: %v", err)
	}
	cliente.UsarProveedorToken(proveedor)

	var respuesta any
	_, err = cliente.Obtener(context.Background(), "/perfiles/usr-12/puntaje", nil, &respuesta)
	if !errors.Is(err, ErrCredenciales) {
		t.Fatalf("error = %v, se esperaba ErrCredenciales", err)
	}
	if peticiones.Load() != 2 {
		t.Fatalf("peticiones a la dependencia = %d, se esperaba 2", peticiones.Load())
	}
}

func TestProveedorToken403NoSeReintenta(t *testing.T) {
	var peticiones, tokens atomic.Int32
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			tokens.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"jwt-1","expires_in":3600}`))
			return
		}
		peticiones.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer servidor.Close()

	proveedor, err := NuevoProveedorToken(servidor.URL, "mid-rutas", "secreto", time.Second)
	if err != nil {
		t.Fatalf("construir el proveedor: %v", err)
	}
	cliente, err := NuevoClienteBase("reputación", servidor.URL, time.Second, "", "")
	if err != nil {
		t.Fatalf("construir el cliente: %v", err)
	}
	cliente.UsarProveedorToken(proveedor)

	var respuesta any
	_, err = cliente.Obtener(context.Background(), "/perfiles/usr-12/puntaje", nil, &respuesta)
	if !errors.Is(err, ErrPermisoDenegado) {
		t.Fatalf("error = %v, se esperaba ErrPermisoDenegado", err)
	}
	if peticiones.Load() != 1 {
		t.Fatalf("peticiones = %d, un 403 no debe reintentarse", peticiones.Load())
	}
	if tokens.Load() != 1 {
		t.Fatalf("peticiones a /token = %d, un 403 no debe forzar renovación", tokens.Load())
	}
}

func TestProveedorTokenSinEndpointFallaComoIndisponible(t *testing.T) {
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer servidor.Close()

	proveedor, err := NuevoProveedorToken(servidor.URL, "mid-rutas", "secreto", time.Second)
	if err != nil {
		t.Fatalf("construir el proveedor: %v", err)
	}
	cliente, err := NuevoClienteBase("reputación", servidor.URL, time.Second, "", "")
	if err != nil {
		t.Fatalf("construir el cliente: %v", err)
	}
	cliente.UsarProveedorToken(proveedor)

	var respuesta any
	_, err = cliente.Obtener(context.Background(), "/perfiles/usr-12/puntaje", nil, &respuesta)
	if !errors.Is(err, ErrNoDisponible) {
		t.Fatalf("error = %v, se esperaba ErrNoDisponible", err)
	}
}

func TestProveedorTokenValidaConfiguracion(t *testing.T) {
	for _, caso := range []struct {
		nombre  string
		url     string
		id      string
		secreto string
		plazo   time.Duration
	}{
		{"url inválida", "no-es-url", "id", "secreto", time.Second},
		{"esquema inválido", "ftp://gateway", "id", "secreto", time.Second},
		{"sin client_id", "http://gateway", "", "secreto", time.Second},
		{"sin client_secret", "http://gateway", "id", "", time.Second},
		{"plazo no positivo", "http://gateway", "id", "secreto", 0},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			if _, err := NuevoProveedorToken(caso.url, caso.id, caso.secreto, caso.plazo); err == nil {
				t.Fatal("se esperaba un error de configuración")
			}
		})
	}
}

func TestProveedorTokenEnviaAlcances(t *testing.T) {
	var alcance string
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			alcance = r.FormValue("scope")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"tok","token_type":"Bearer","expires_in":3600}`))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer servidor.Close()

	proveedor, err := NuevoProveedorToken(servidor.URL, "mid-rutas", "secreto", time.Second, "rutas:leer", "perfiles:leer")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := proveedor.Token(context.Background()); err != nil {
		t.Fatal(err)
	}
	if alcance != "rutas:leer perfiles:leer" {
		t.Fatalf("scope = %q", alcance)
	}
}
