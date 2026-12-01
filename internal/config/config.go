// Package config reúne la lectura de variables de entorno del MID.
//
// Cada valor tiene un defecto seguro; un valor inválido se registra y se
// ignora en favor del defecto en lugar de impedir el arranque.
package config

import (
	"fmt"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config reúne todo lo que el proceso necesita del entorno.
type Config struct {
	SecretoGateway string
	GatewayURL     string
	// TimeoutToken es el plazo de la petición de token client_credentials al gateway.
	TimeoutToken time.Duration

	URLRutasCRUD      string
	TimeoutRutas      time.Duration
	TokenRutas        string
	ClientIDRutas     string
	ClientSecretRutas string

	URLReputacion          string
	TimeoutReputacion      time.Duration
	TokenReputacion        string
	ClientIDReputacion     string
	ClientSecretReputacion string

	URLORS     string
	ClaveORS   string
	PerfilORS  string
	TimeoutORS time.Duration
	CacheORS   time.Duration

	RadioM       float64
	Concurrencia int
}

// Cargar lee el entorno y devuelve la configuración efectiva.
func Cargar() Config {
	cfg := Config{
		SecretoGateway:         variable("GATEWAY_SECRET", ""),
		GatewayURL:             variable("GATEWAY_URL", ""),
		TimeoutToken:           milisegundos("TOKEN_TIMEOUT_MS", 3000),
		URLRutasCRUD:           variable("RUTAS_CRUD_URL", "http://127.0.0.1:8081"),
		TimeoutRutas:           milisegundos("RUTAS_TIMEOUT_MS", 3000),
		TokenRutas:             variable("RUTAS_TOKEN", ""),
		ClientIDRutas:          variable("RUTAS_CLIENT_ID", ""),
		ClientSecretRutas:      variable("RUTAS_CLIENT_SECRET", ""),
		URLReputacion:          variable("REPUTACION_URL", "http://127.0.0.1:8083"),
		TimeoutReputacion:      milisegundos("REPUTACION_TIMEOUT_MS", 2000),
		TokenReputacion:        variable("REPUTACION_TOKEN", ""),
		ClientIDReputacion:     variable("REPUTACION_CLIENT_ID", ""),
		ClientSecretReputacion: variable("REPUTACION_CLIENT_SECRET", ""),
		URLORS:                 variable("ORS_URL", "https://api.openrouteservice.org"),
		ClaveORS:               os.Getenv("ORS_API_KEY"),
		PerfilORS:              variable("ORS_PROFILE", "driving-car"),
		TimeoutORS:             milisegundos("ORS_TIMEOUT_MS", 4000),
		CacheORS:               time.Duration(enteroPositivo("ORS_CACHE_TTL_S", 3600)) * time.Second,
		// Los defectos replican app.RadioDefectoM y app.ConcurrenciaDefecto
		// para no acoplar config con la capa de aplicación.
		RadioM:       numeroPositivo("RADIO_M", 800),
		Concurrencia: enteroPositivo("REPUTACION_CONCURRENCIA", 4),
	}
	if cfg.ClientIDReputacion != "" && cfg.ClientIDReputacion == cfg.ClientIDRutas && cfg.ClientSecretReputacion == "" {
		cfg.ClientSecretReputacion = cfg.ClientSecretRutas
	}
	return cfg
}

// Validar rechaza una configuración de credenciales que dejaría al MID llamando a un vecino
// sin token: el id y el secreto de cada dependencia van juntos y necesitan GATEWAY_URL. Un
// valor mal escrito de un plazo se corrige con su defecto, pero esto no: es un error de despliegue.
func (c Config) Validar() error {
	pares := []struct{ prefijo, id, secreto string }{
		{"RUTAS", c.ClientIDRutas, c.ClientSecretRutas},
		{"REPUTACION", c.ClientIDReputacion, c.ClientSecretReputacion},
	}
	for _, par := range pares {
		if (par.id == "") != (par.secreto == "") {
			return fmt.Errorf("%s_CLIENT_ID y %s_CLIENT_SECRET deben definirse juntos", par.prefijo, par.prefijo)
		}
		if par.id != "" && c.GatewayURL == "" {
			return fmt.Errorf("%s_CLIENT_ID y %s_CLIENT_SECRET requieren GATEWAY_URL", par.prefijo, par.prefijo)
		}
	}
	return nil
}

func variable(nombre, defecto string) string {
	if valor := strings.TrimSpace(os.Getenv(nombre)); valor != "" {
		return valor
	}
	return defecto
}

// milisegundos convierte una variable de entorno en plazo. Un valor ausente,
// no numérico o no positivo vuelve al defecto seguro.
func milisegundos(nombre string, defecto int) time.Duration {
	return time.Duration(enteroPositivo(nombre, defecto)) * time.Millisecond
}

func numeroPositivo(nombre string, defecto float64) float64 {
	crudo := strings.TrimSpace(os.Getenv(nombre))
	if crudo == "" {
		return defecto
	}
	valor, err := strconv.ParseFloat(crudo, 64)
	if err != nil || math.IsNaN(valor) || math.IsInf(valor, 0) || valor <= 0 {
		log.Printf("rutas-mid: %s=%q no es un número positivo; se usa %g", nombre, crudo, defecto)
		return defecto
	}
	return valor
}

func enteroPositivo(nombre string, defecto int) int {
	crudo := strings.TrimSpace(os.Getenv(nombre))
	if crudo == "" {
		return defecto
	}
	valor, err := strconv.Atoi(crudo)
	if err != nil || valor <= 0 {
		log.Printf("rutas-mid: %s=%q no es un entero positivo; se usa %d", nombre, crudo, defecto)
		return defecto
	}
	return valor
}
