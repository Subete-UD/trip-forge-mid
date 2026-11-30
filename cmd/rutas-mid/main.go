package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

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

	clienteRutas, err := rutascrud.NuevoClienteRutas(cfg.URLRutasCRUD, cfg.TimeoutRutas, cfg.SecretoGateway, cfg.TokenRutas)
	if err != nil {
		return err
	}
	clienteReputacion, err := reputacion.NuevoClienteReputacion(cfg.URLReputacion, cfg.TimeoutReputacion, cfg.SecretoGateway, cfg.TokenReputacion)
	if err != nil {
		return err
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
