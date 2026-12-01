package config

import (
	"testing"
	"time"
)

// limpiar deja sin definir todas las variables que lee Cargar, para que una prueba no
// dependa del entorno de quien la corre.
func limpiar(t *testing.T) {
	t.Helper()
	for _, nombre := range []string{
		"GATEWAY_SECRET", "GATEWAY_URL", "RUTAS_CRUD_URL", "RUTAS_TIMEOUT_MS", "RUTAS_TOKEN", "RUTAS_CLIENT_ID",
		"RUTAS_CLIENT_SECRET", "REPUTACION_URL", "REPUTACION_TIMEOUT_MS", "REPUTACION_TOKEN", "REPUTACION_CLIENT_ID",
		"REPUTACION_CLIENT_SECRET", "ORS_URL", "ORS_API_KEY", "ORS_PROFILE", "ORS_TIMEOUT_MS", "ORS_CACHE_TTL_S",
		"RADIO_M", "REPUTACION_CONCURRENCIA", "TOKEN_TIMEOUT_MS",
	} {
		t.Setenv(nombre, "")
	}
}

func TestCargarUsaLosDefectos(t *testing.T) {
	limpiar(t)
	cfg := Cargar()
	if cfg.URLRutasCRUD != "http://127.0.0.1:8081" || cfg.URLReputacion != "http://127.0.0.1:8083" {
		t.Errorf("URLs por defecto = %q y %q", cfg.URLRutasCRUD, cfg.URLReputacion)
	}
	if cfg.TimeoutRutas != 3*time.Second || cfg.TimeoutReputacion != 2*time.Second || cfg.TimeoutORS != 4*time.Second {
		t.Errorf("plazos por defecto = %v, %v, %v", cfg.TimeoutRutas, cfg.TimeoutReputacion, cfg.TimeoutORS)
	}
	if cfg.TimeoutToken != 3*time.Second {
		t.Errorf("TimeoutToken = %v, se esperaban 3s por defecto", cfg.TimeoutToken)
	}
	if cfg.RadioM != 800 || cfg.Concurrencia != 4 || cfg.CacheORS != time.Hour || cfg.PerfilORS != "driving-car" {
		t.Errorf("radio=%v concurrencia=%d cache=%v perfil=%q", cfg.RadioM, cfg.Concurrencia, cfg.CacheORS, cfg.PerfilORS)
	}
}

func TestCargarLeeLasVariablesDefinidas(t *testing.T) {
	limpiar(t)
	t.Setenv("RUTAS_CRUD_URL", "  http://crud:8081  ")
	t.Setenv("RUTAS_TIMEOUT_MS", "1500")
	t.Setenv("ORS_API_KEY", "clave")
	t.Setenv("RADIO_M", "650.5")
	t.Setenv("REPUTACION_CONCURRENCIA", "9")
	t.Setenv("ORS_CACHE_TTL_S", "60")
	cfg := Cargar()
	if cfg.URLRutasCRUD != "http://crud:8081" {
		t.Errorf("URLRutasCRUD = %q, se esperaba el valor sin espacios", cfg.URLRutasCRUD)
	}
	if cfg.TimeoutRutas != 1500*time.Millisecond || cfg.ClaveORS != "clave" || cfg.RadioM != 650.5 || cfg.Concurrencia != 9 || cfg.CacheORS != time.Minute {
		t.Errorf("config = %+v", cfg)
	}
}

func TestCargarReutilizaElSecretoCuandoLosClientesCoinciden(t *testing.T) {
	limpiar(t)
	t.Setenv("GATEWAY_URL", "http://gw")
	t.Setenv("RUTAS_CLIENT_ID", "rutas-mid")
	t.Setenv("RUTAS_CLIENT_SECRET", "secreto-de-prueba")
	t.Setenv("REPUTACION_CLIENT_ID", "rutas-mid")
	cfg := Cargar()
	if cfg.ClientSecretReputacion != cfg.ClientSecretRutas {
		t.Fatal("Reputación debe reutilizar el secreto del mismo cliente")
	}
	if err := cfg.Validar(); err != nil {
		t.Fatal(err)
	}
}

func TestCargarLeeElPlazoDelToken(t *testing.T) {
	limpiar(t)
	t.Setenv("TOKEN_TIMEOUT_MS", "500")
	if got := Cargar().TimeoutToken; got != 500*time.Millisecond {
		t.Errorf("TimeoutToken = %v, se esperaban 500ms", got)
	}
}

func TestCargarIgnoraLosValoresInvalidosYUsaElDefecto(t *testing.T) {
	limpiar(t)
	for nombre, valor := range map[string]string{
		"TOKEN_TIMEOUT_MS": "rápido", "RUTAS_TIMEOUT_MS": "-5", "RADIO_M": "NaN", "REPUTACION_CONCURRENCIA": "0", "ORS_CACHE_TTL_S": "1.5",
	} {
		t.Setenv(nombre, valor)
	}
	cfg := Cargar()
	if cfg.TimeoutToken != 3*time.Second || cfg.TimeoutRutas != 3*time.Second || cfg.RadioM != 800 || cfg.Concurrencia != 4 || cfg.CacheORS != time.Hour {
		t.Errorf("con valores inválidos se esperaban los defectos: %+v", cfg)
	}
}

// Una pareja de credenciales a medias o sin GATEWAY_URL no daba error: el MID arrancaba y
// llamaba a los vecinos sin token, y el síntoma era un 503 sin causa clara.
func TestValidarRechazaCredencialesIncompletas(t *testing.T) {
	casos := []struct {
		nombre  string
		entorno map[string]string
		falla   bool
	}{
		{"sin credenciales", nil, false},
		{"token estático sin gateway", map[string]string{"RUTAS_TOKEN": "t"}, false},
		{"par completo de rutas con gateway", map[string]string{"GATEWAY_URL": "http://gw", "RUTAS_CLIENT_ID": "a", "RUTAS_CLIENT_SECRET": "b"}, false},
		{"par completo de ambos con gateway", map[string]string{"GATEWAY_URL": "http://gw", "RUTAS_CLIENT_ID": "a", "RUTAS_CLIENT_SECRET": "b", "REPUTACION_CLIENT_ID": "c", "REPUTACION_CLIENT_SECRET": "d"}, false},
		{"solo el id de rutas", map[string]string{"GATEWAY_URL": "http://gw", "RUTAS_CLIENT_ID": "a"}, true},
		{"solo el secreto de rutas", map[string]string{"GATEWAY_URL": "http://gw", "RUTAS_CLIENT_SECRET": "b"}, true},
		{"solo el id de reputación", map[string]string{"GATEWAY_URL": "http://gw", "REPUTACION_CLIENT_ID": "c"}, true},
		{"cliente distinto de reputación sin secreto", map[string]string{"GATEWAY_URL": "http://gw", "RUTAS_CLIENT_ID": "a", "RUTAS_CLIENT_SECRET": "b", "REPUTACION_CLIENT_ID": "c"}, true},
		{"par de rutas sin GATEWAY_URL", map[string]string{"RUTAS_CLIENT_ID": "a", "RUTAS_CLIENT_SECRET": "b"}, true},
		{"par de reputación sin GATEWAY_URL", map[string]string{"REPUTACION_CLIENT_ID": "c", "REPUTACION_CLIENT_SECRET": "d"}, true},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			limpiar(t)
			for nombre, valor := range caso.entorno {
				t.Setenv(nombre, valor)
			}
			err := Cargar().Validar()
			if caso.falla && err == nil {
				t.Fatal("se esperaba un error por la configuración incompleta")
			}
			if !caso.falla && err != nil {
				t.Fatalf("no se esperaba error, se obtuvo %v", err)
			}
		})
	}
}
