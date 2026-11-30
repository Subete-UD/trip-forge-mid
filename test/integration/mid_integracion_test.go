package integration

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Subete-UD/trip-forge-mid/internal/adapters/http"
	"github.com/Subete-UD/trip-forge-mid/internal/adapters/ors"
	"github.com/Subete-UD/trip-forge-mid/internal/adapters/reputacion"
	"github.com/Subete-UD/trip-forge-mid/internal/adapters/rutascrud"
	"github.com/Subete-UD/trip-forge-mid/internal/app"
)

// El doble del CRUD devuelve todas sus rutas en una sola página; la capa de
// aplicación ya aplica los filtros de estado, ventana y conductor de forma
// defensiva, así que el doble no necesita interpretar la consulta.
type crudDoble struct {
	mu    sync.Mutex
	rutas []map[string]any
}

func (d *crudDoble) agregar(ruta map[string]any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.rutas = append(d.rutas, ruta)
}

func (d *crudDoble) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || r.URL.Path != "/rutas" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	d.mu.Lock()
	items := make([]map[string]any, len(d.rutas))
	copy(items, d.rutas)
	d.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"items":  items,
		"total":  len(items),
		"limit":  100,
		"offset": 0,
	})
}

// rutaCruda arma una ruta en el JSON que publica el CRUD.
func rutaCruda(id, conductor string, salida time.Time, trazado [][]float64) map[string]any {
	return map[string]any{
		"id":               id,
		"conductorId":      conductor,
		"origen":           map[string]any{"nombre": "Origen", "punto": map[string]any{"type": "Point", "coordinates": []float64{-74.06, 4.65}}},
		"destino":          map[string]any{"nombre": "Destino", "punto": map[string]any{"type": "Point", "coordinates": []float64{-74.04, 4.65}}},
		"trazado":          map[string]any{"type": "LineString", "coordinates": trazado},
		"salida":           salida.UTC().Format(time.RFC3339),
		"cuposTotales":     3,
		"cuposDisponibles": 2,
		"precioTotal":      15000,
		"estado":           "abierta",
	}
}

// perfilReputacion es la respuesta configurable del doble de reputación.
type perfilReputacion struct {
	puntaje             float64
	insignia            string
	viajesCompletados   *int
	tasaCancelacion     *float64
	totalCalificaciones *int
}

type reputacionDoble struct {
	mu        sync.Mutex
	perfiles  map[string]perfilReputacion
	caido     bool
	consultas map[string]int
}

func nuevaReputacionDoble() *reputacionDoble {
	return &reputacionDoble{perfiles: map[string]perfilReputacion{}, consultas: map[string]int{}}
}

func (d *reputacionDoble) configurar(conductor string, perfil perfilReputacion) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.perfiles[conductor] = perfil
}

func (d *reputacionDoble) marcarCaido(caido bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.caido = caido
}

func (d *reputacionDoble) consultasDe(conductor string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.consultas[conductor]
}

func (d *reputacionDoble) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	partes := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if r.Method != http.MethodGet || len(partes) != 3 || partes[0] != "perfiles" || partes[2] != "puntaje" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	conductor := partes[1]
	d.mu.Lock()
	caido := d.caido
	perfil, existe := d.perfiles[conductor]
	d.consultas[conductor]++
	d.mu.Unlock()

	if caido {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if !existe {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"codigo":"no_encontrada","mensaje":"El perfil no existe","detalle":{}}`))
		return
	}
	respuesta := map[string]any{"puntaje": perfil.puntaje, "insignia": perfil.insignia}
	if perfil.viajesCompletados != nil {
		respuesta["viajesCompletados"] = *perfil.viajesCompletados
	}
	if perfil.tasaCancelacion != nil {
		respuesta["tasaCancelacion"] = *perfil.tasaCancelacion
	}
	if perfil.totalCalificaciones != nil {
		respuesta["totalCalificaciones"] = *perfil.totalCalificaciones
	}
	_ = json.NewEncoder(w).Encode(respuesta)
}

// nuevoMID arma el servicio completo contra los dobles indicados y devuelve
// el servidor HTTP del MID.
func nuevoMID(t *testing.T, crudURL, reputacionURL, orsURL string) *httptest.Server {
	t.Helper()
	clienteRutas, err := rutascrud.NuevoClienteRutas(crudURL, 3*time.Second, "", "")
	if err != nil {
		t.Fatalf("cliente de rutas: %v", err)
	}
	clienteReputacion, err := reputacion.NuevoClienteReputacion(reputacionURL, 2*time.Second, "", "")
	if err != nil {
		t.Fatalf("cliente de reputación: %v", err)
	}
	servicio, err := app.NuevoServicio(clienteRutas, clienteReputacion, app.Opciones{RadioM: 800, Concurrencia: 4})
	if err != nil {
		t.Fatalf("servicio del MID: %v", err)
	}
	var proveedores []app.ProveedorVial
	if orsURL != "" {
		proveedor, err := ors.NuevoClienteORS(orsURL, "clave", "driving-car", time.Second, time.Minute)
		if err != nil {
			t.Fatalf("cliente ORS: %v", err)
		}
		proveedores = append(proveedores, proveedor)
	}
	servidor := httptest.NewServer(httpapi.RouterMID(servicio, proveedores...))
	t.Cleanup(servidor.Close)
	return servidor
}

// entornoMID reúne los tres dobles y el servidor del MID.
type entornoMID struct {
	crud       *crudDoble
	reputacion *reputacionDoble
	servidor   *httptest.Server
}

func nuevoEntornoMID(t *testing.T) *entornoMID {
	t.Helper()
	crud := &crudDoble{}
	servidorCRUD := httptest.NewServer(crud)
	t.Cleanup(servidorCRUD.Close)

	reputacion := nuevaReputacionDoble()
	servidorReputacion := httptest.NewServer(reputacion)
	t.Cleanup(servidorReputacion.Close)

	return &entornoMID{
		crud:       crud,
		reputacion: reputacion,
		servidor:   nuevoMID(t, servidorCRUD.URL, servidorReputacion.URL, ""),
	}
}

func peticion(t *testing.T, servidor *httptest.Server, metodo, ruta, cuerpo string) (int, []byte) {
	t.Helper()
	var lector io.Reader
	if cuerpo != "" {
		lector = strings.NewReader(cuerpo)
	}
	peticion, err := http.NewRequest(metodo, servidor.URL+ruta, lector)
	if err != nil {
		t.Fatalf("crear la petición: %v", err)
	}
	if cuerpo != "" {
		peticion.Header.Set("Content-Type", "application/json")
	}
	cliente := &http.Client{Timeout: 10 * time.Second}
	respuesta, err := cliente.Do(peticion)
	if err != nil {
		t.Fatalf("%s %s: %v", metodo, ruta, err)
	}
	defer respuesta.Body.Close()
	datos, err := io.ReadAll(respuesta.Body)
	if err != nil {
		t.Fatalf("leer la respuesta: %v", err)
	}
	return respuesta.StatusCode, datos
}

func consultaCompatibles(desde, hasta time.Time) string {
	return fmt.Sprintf(
		"/rutas/compatibles?origenLat=4.6500&origenLng=-74.0550&destinoLat=4.6500&destinoLng=-74.0450&desde=%s&hasta=%s",
		desde.UTC().Format(time.RFC3339), hasta.UTC().Format(time.RFC3339),
	)
}

func trazadoSimple(sentido bool) [][]float64 {
	if sentido {
		return [][]float64{{-74.0600, 4.6500}, {-74.0400, 4.6500}}
	}
	return [][]float64{{-74.0400, 4.6500}, {-74.0600, 4.6500}}
}

func TestMIDBusquedaOrdenaYExcluyeConductores(t *testing.T) {
	entorno := nuevoEntornoMID(t)
	desde := time.Now().UTC().Add(time.Hour)
	hasta := desde.Add(72 * time.Hour)
	salida := desde.Add(2 * time.Hour)

	entorno.crud.agregar(rutaCruda("r1", "usr-12", salida, trazadoSimple(true)))
	entorno.crud.agregar(rutaCruda("r2", "usr-13", salida, trazadoSimple(true)))
	entorno.crud.agregar(rutaCruda("r3", "usr-14", salida, trazadoSimple(true)))
	entorno.crud.agregar(rutaCruda("r4", "usr-16", salida, trazadoSimple(false)))
	entorno.crud.agregar(rutaCruda("r5", "usr-15", salida, trazadoSimple(true)))

	entorno.reputacion.configurar("usr-12", perfilReputacion{puntaje: 4.9, insignia: "confiable"})
	entorno.reputacion.configurar("usr-13", perfilReputacion{puntaje: 3.2, insignia: "regular"})
	entorno.reputacion.configurar("usr-14", perfilReputacion{puntaje: 1.0, insignia: "en_observacion"})
	// usr-15 queda sin perfil: reputación responde 404 y el MID omite sus rutas.
	entorno.reputacion.configurar("usr-16", perfilReputacion{puntaje: 5, insignia: "confiable"})

	estado, cuerpo := peticion(t, entorno.servidor, http.MethodGet, consultaCompatibles(desde, hasta), "")
	if estado != http.StatusOK {
		t.Fatalf("GET compatibles = %d: %s", estado, cuerpo)
	}
	var resultado struct {
		RadioM float64 `json:"radioM"`
		Items  []struct {
			Ruta struct {
				ID          string `json:"id"`
				ConductorID string `json:"conductorId"`
			} `json:"ruta"`
			DistanciaOrigenM  float64 `json:"distanciaOrigenM"`
			DistanciaDestinoM float64 `json:"distanciaDestinoM"`
			Puntaje           float64 `json:"puntaje"`
			PuntajeConductor  float64 `json:"puntajeConductor"`
			Insignia          string  `json:"insignia"`
		} `json:"items"`
	}
	if err := json.Unmarshal(cuerpo, &resultado); err != nil {
		t.Fatalf("decodificar la búsqueda: %v (%s)", err, cuerpo)
	}
	if resultado.RadioM != 800 {
		t.Fatalf("radioM = %v", resultado.RadioM)
	}
	if len(resultado.Items) != 2 {
		t.Fatalf("items = %d: %s", len(resultado.Items), cuerpo)
	}
	if resultado.Items[0].Ruta.ID != "r1" || resultado.Items[1].Ruta.ID != "r2" {
		t.Fatalf("orden inesperado: %s", cuerpo)
	}
	for _, item := range resultado.Items {
		if item.Ruta.ID == "r3" || item.Ruta.ID == "r4" || item.Ruta.ID == "r5" {
			t.Fatalf("la búsqueda incluyó una ruta que debía excluir: %s", cuerpo)
		}
		if item.DistanciaOrigenM < 0 || item.DistanciaOrigenM >= 800 {
			t.Fatalf("distanciaOrigenM = %v", item.DistanciaOrigenM)
		}
		if item.DistanciaDestinoM < 0 || item.DistanciaDestinoM >= 800 {
			t.Fatalf("distanciaDestinoM = %v", item.DistanciaDestinoM)
		}
	}
	if primera := resultado.Items[0]; primera.Insignia != "confiable" || primera.PuntajeConductor != 4.9 {
		t.Fatalf("reputación de la primera = insignia %q puntaje %v", primera.Insignia, primera.PuntajeConductor)
	}
	if esperado := (resultado.Items[0].DistanciaOrigenM+resultado.Items[0].DistanciaDestinoM)/100 - 4.9*2; resultado.Items[0].Puntaje != esperado {
		t.Fatalf("puntaje = %v, se esperaba %v", resultado.Items[0].Puntaje, esperado)
	}

	for _, conductor := range []string{"usr-12", "usr-13", "usr-14", "usr-15"} {
		if consultas := entorno.reputacion.consultasDe(conductor); consultas != 1 {
			t.Fatalf("consultas a %s = %d, se esperaba una", conductor, consultas)
		}
	}
	if consultas := entorno.reputacion.consultasDe("usr-16"); consultas != 0 {
		t.Fatalf("no se debía consultar a la ruta en sentido contrario: %d", consultas)
	}
}

func TestMIDBusquedaSinCandidatosNoConsultaReputacion(t *testing.T) {
	entorno := nuevoEntornoMID(t)
	desde := time.Now().UTC().Add(time.Hour)
	hasta := desde.Add(72 * time.Hour)

	lejana := trazadoSimple(true)
	lejana[0][0], lejana[0][1] = -74.40, 4.90 // fuera del radio de 800 m
	entorno.crud.agregar(rutaCruda("r1", "usr-12", desde.Add(time.Hour), lejana))
	entorno.reputacion.configurar("usr-12", perfilReputacion{puntaje: 5, insignia: "confiable"})
	entorno.reputacion.marcarCaido(true)

	estado, cuerpo := peticion(t, entorno.servidor, http.MethodGet, consultaCompatibles(desde, hasta), "")
	if estado != http.StatusOK {
		t.Fatalf("estado = %d: %s", estado, cuerpo)
	}
	if !strings.Contains(string(cuerpo), `"items":[]`) {
		t.Fatalf("items debe ser vacío: %s", cuerpo)
	}
	if consultas := entorno.reputacion.consultasDe("usr-12"); consultas != 0 {
		t.Fatalf("no se debía consultar reputación sin candidatos: %d", consultas)
	}
}

func TestMIDBusquedaConReputacionCaidaResponde503(t *testing.T) {
	entorno := nuevoEntornoMID(t)
	desde := time.Now().UTC().Add(time.Hour)
	hasta := desde.Add(72 * time.Hour)

	entorno.crud.agregar(rutaCruda("r1", "usr-12", desde.Add(time.Hour), trazadoSimple(true)))
	entorno.reputacion.configurar("usr-12", perfilReputacion{puntaje: 4.9, insignia: "confiable"})
	entorno.reputacion.marcarCaido(true)

	estado, cuerpo := peticion(t, entorno.servidor, http.MethodGet, consultaCompatibles(desde, hasta), "")
	if estado != http.StatusServiceUnavailable {
		t.Fatalf("estado = %d: %s", estado, cuerpo)
	}
	var errorBody struct {
		Codigo  string         `json:"codigo"`
		Detalle map[string]any `json:"detalle"`
	}
	if err := json.Unmarshal(cuerpo, &errorBody); err != nil {
		t.Fatalf("decodificar el error: %v", err)
	}
	if errorBody.Codigo != "dependencia_no_disponible" || errorBody.Detalle["servicio"] != "reputacion" {
		t.Fatalf("error = %+v", errorBody)
	}
}

func TestMIDBusquedaRechazaVentanaInvalida(t *testing.T) {
	entorno := nuevoEntornoMID(t)
	desde := time.Now().UTC().Add(2 * time.Hour)
	estado, cuerpo := peticion(t, entorno.servidor, http.MethodGet, consultaCompatibles(desde, desde.Add(-time.Hour)), "")
	if estado != http.StatusBadRequest {
		t.Fatalf("estado = %d: %s", estado, cuerpo)
	}
	var errorBody struct {
		Codigo  string         `json:"codigo"`
		Detalle map[string]any `json:"detalle"`
	}
	if err := json.Unmarshal(cuerpo, &errorBody); err != nil {
		t.Fatalf("decodificar el error: %v", err)
	}
	if errorBody.Codigo != "solicitud_invalida" || errorBody.Detalle["campo"] != "hasta" {
		t.Fatalf("error = %+v", errorBody)
	}
}

func TestMIDPanelConOcupacionYReputacion(t *testing.T) {
	entorno := nuevoEntornoMID(t)
	base := time.Now().UTC().Add(24 * time.Hour)

	primera := rutaCruda("r1", "usr-12", base.Add(30*time.Hour), trazadoSimple(true))
	segunda := rutaCruda("r2", "usr-12", base.Add(50*time.Hour), trazadoSimple(true))
	ajena := rutaCruda("r3", "usr-99", base.Add(40*time.Hour), trazadoSimple(true))
	entorno.crud.agregar(primera)
	entorno.crud.agregar(segunda)
	entorno.crud.agregar(ajena)

	viajes := 12
	tasa := 0.05
	total := 9
	entorno.reputacion.configurar("usr-12", perfilReputacion{
		puntaje:             4.7,
		insignia:            "confiable",
		viajesCompletados:   &viajes,
		tasaCancelacion:     &tasa,
		totalCalificaciones: &total,
	})

	estado, cuerpo := peticion(t, entorno.servidor, http.MethodGet, "/conductores/usr-12/panel", "")
	if estado != http.StatusOK {
		t.Fatalf("GET panel = %d: %s", estado, cuerpo)
	}
	var panel struct {
		ConductorID       string   `json:"conductorId"`
		Puntaje           float64  `json:"puntaje"`
		Insignia          string   `json:"insignia"`
		ViajesCompletados *int     `json:"viajesCompletados"`
		TasaCancelacion   *float64 `json:"tasaCancelacion"`
		Rutas             []struct {
			Ruta struct {
				ID          string    `json:"id"`
				ConductorID string    `json:"conductorId"`
				Salida      time.Time `json:"salida"`
			} `json:"ruta"`
			Ocupados int `json:"ocupados"`
		} `json:"rutas"`
	}
	if err := json.Unmarshal(cuerpo, &panel); err != nil {
		t.Fatalf("decodificar el panel: %v (%s)", err, cuerpo)
	}
	if panel.ConductorID != "usr-12" || panel.Puntaje != 4.7 || panel.Insignia != "confiable" {
		t.Fatalf("panel = %s", cuerpo)
	}
	if panel.ViajesCompletados == nil || *panel.ViajesCompletados != 12 {
		t.Fatalf("viajesCompletados = %v", panel.ViajesCompletados)
	}
	if panel.TasaCancelacion == nil || *panel.TasaCancelacion != 0.05 {
		t.Fatalf("tasaCancelacion = %v", panel.TasaCancelacion)
	}
	if len(panel.Rutas) != 2 {
		t.Fatalf("rutas = %d, se esperaban solo las del conductor: %s", len(panel.Rutas), cuerpo)
	}
	if panel.Rutas[0].Ruta.ID != "r1" || panel.Rutas[0].Ocupados != 1 {
		t.Fatalf("primera ruta = %s", cuerpo)
	}
	if panel.Rutas[1].Ruta.ID != "r2" {
		t.Fatalf("orden de rutas inesperado: %s", cuerpo)
	}
}

func TestMIDPanelSinPerfilResponde404(t *testing.T) {
	entorno := nuevoEntornoMID(t)
	estado, cuerpo := peticion(t, entorno.servidor, http.MethodGet, "/conductores/usr-99/panel", "")
	if estado != http.StatusNotFound {
		t.Fatalf("estado = %d: %s", estado, cuerpo)
	}
}

func orsDoble(t *testing.T, estado int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, "/v2/directions/") {
			t.Errorf("petición ORS inesperada: %s %s", r.Method, r.URL.Path)
		}
		if estado != http.StatusOK {
			w.WriteHeader(estado)
			return
		}
		w.Header().Set("Content-Type", "application/geo+json")
		_, _ = w.Write([]byte(`{"type":"FeatureCollection","features":[{"geometry":{"type":"LineString","coordinates":[[-74.06,4.65],[-74.05,4.66],[-74.04,4.70]]}}]}`))
	}))
}

func TestMIDTrazadosDevuelveLineString(t *testing.T) {
	crud := &crudDoble{}
	servidorCRUD := httptest.NewServer(crud)
	t.Cleanup(servidorCRUD.Close)
	reputacion := nuevaReputacionDoble()
	servidorReputacion := httptest.NewServer(reputacion)
	t.Cleanup(servidorReputacion.Close)
	servidorORS := orsDoble(t, http.StatusOK)
	t.Cleanup(servidorORS.Close)

	servidor := nuevoMID(t, servidorCRUD.URL, servidorReputacion.URL, servidorORS.URL)
	estado, cuerpo := peticion(t, servidor, http.MethodPost, "/interno/trazados",
		`{"origen":{"type":"Point","coordinates":[-74.06,4.65]},"destino":{"type":"Point","coordinates":[-74.04,4.70]}}`)
	if estado != http.StatusOK {
		t.Fatalf("POST trazados = %d: %s", estado, cuerpo)
	}
	var trazado struct {
		Type        string      `json:"type"`
		Coordinates [][]float64 `json:"coordinates"`
	}
	if err := json.Unmarshal(cuerpo, &trazado); err != nil {
		t.Fatalf("decodificar el trazado: %v", err)
	}
	if trazado.Type != "LineString" || len(trazado.Coordinates) != 3 {
		t.Fatalf("trazado = %s", cuerpo)
	}
}

func TestMIDTrazadosSinProveedorResponde503(t *testing.T) {
	entorno := nuevoEntornoMID(t) // sin ORS: nuevoMID recibió orsURL vacío
	estado, cuerpo := peticion(t, entorno.servidor, http.MethodPost, "/interno/trazados",
		`{"origen":{"type":"Point","coordinates":[-74.06,4.65]},"destino":{"type":"Point","coordinates":[-74.04,4.70]}}`)
	if estado != http.StatusServiceUnavailable {
		t.Fatalf("estado = %d: %s", estado, cuerpo)
	}
	var errorBody struct {
		Detalle map[string]any `json:"detalle"`
	}
	if err := json.Unmarshal(cuerpo, &errorBody); err != nil || errorBody.Detalle["servicio"] != "openrouteservice" {
		t.Fatalf("error = %s", cuerpo)
	}
}
