package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/Subete-UD/trip-forge-mid/internal/adapters/gateway"
	"github.com/Subete-UD/trip-forge-mid/internal/adapters/http"
	"github.com/Subete-UD/trip-forge-mid/internal/adapters/ors"
	"github.com/Subete-UD/trip-forge-mid/internal/adapters/reputacion"
	"github.com/Subete-UD/trip-forge-mid/internal/adapters/rutascrud"
	"github.com/Subete-UD/trip-forge-mid/internal/app"
	"github.com/Subete-UD/trip-forge-mid/internal/config"
)

func main() {
	if err := ejecutar(); err != nil {
		log.Fatalf("rutas-mid: %v", err)
	}
}

func ejecutar() error {
	ctx, detener := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer detener()

	cfg := config.Cargar()
	if err := cfg.Validar(); err != nil {
		return fmt.Errorf("configuración inválida: %w", err)
	}

	clienteRutas, err := rutascrud.NuevoClienteRutas(cfg.URLRutasCRUD, cfg.TimeoutRutas, cfg.SecretoGateway, cfg.TokenRutas)
	if err != nil {
		return err
	}
	clienteReputacion, err := reputacion.NuevoClienteReputacion(cfg.URLReputacion, cfg.TimeoutReputacion, cfg.SecretoGateway, cfg.TokenReputacion)
	if err != nil {
		return err
	}

	// Con GATEWAY_URL y credenciales de cliente cada dependencia se llama a
	// través del gateway con su propio token y alcance mínimo; sin ellas los
	// clientes conservan el token estático de GATEWAY_SECRET/RUTAS_TOKEN.
	if cfg.GatewayURL != "" {
		if err := usarGatewayRutas(cfg, clienteRutas); err != nil {
			return err
		}
		if err := usarGatewayReputacion(cfg, clienteReputacion); err != nil {
			return err
		}
	}

	servicio, err := app.NuevoServicio(clienteRutas, clienteReputacion, app.Opciones{
		RadioM:       cfg.RadioM,
		Concurrencia: cfg.Concurrencia,
	})
	if err != nil {
		return err
	}
	proveedorORS, err := ors.NuevoClienteORS(cfg.URLORS, cfg.ClaveORS, cfg.PerfilORS, cfg.TimeoutORS, cfg.CacheORS)
	if err != nil {
		return err
	}
	generador, err := app.NuevoGeneradorTrazado(proveedorORS)
	if err != nil {
		return err
	}
	return httpapi.ServirMID(ctx, servicio, generador)
}

// usarGatewayRutas activa el proveedor de token del gateway para el CRUD con
// el alcance mínimo de lectura de rutas.
func usarGatewayRutas(cfg config.Config, cliente *rutascrud.ClienteRutas) error {
	if cfg.ClientIDRutas == "" || cfg.ClientSecretRutas == "" {
		return nil
	}
	proveedor, err := gateway.NuevoProveedorToken(cfg.GatewayURL, cfg.ClientIDRutas, cfg.ClientSecretRutas, cfg.TimeoutToken, "rutas:leer")
	if err != nil {
		return err
	}
	cliente.UsarProveedorToken(proveedor)
	return nil
}

// usarGatewayReputacion activa el proveedor de token del gateway para el
// servicio de reputación con el alcance mínimo de lectura de perfiles.
func usarGatewayReputacion(cfg config.Config, cliente *reputacion.ClienteReputacion) error {
	if cfg.ClientIDReputacion == "" || cfg.ClientSecretReputacion == "" {
		return nil
	}
	proveedor, err := gateway.NuevoProveedorToken(cfg.GatewayURL, cfg.ClientIDReputacion, cfg.ClientSecretReputacion, cfg.TimeoutToken, "perfiles:leer")
	if err != nil {
		return err
	}
	cliente.UsarProveedorToken(proveedor)
	return nil
}
