package ors

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Subete-UD/trip-forge-mid/internal/adapters/gateway"
	"github.com/Subete-UD/trip-forge-mid/internal/app"
	"github.com/Subete-UD/trip-forge-mid/internal/domain"
)

const (
	maxRespuesta = 4 << 10
)

type trazadoJSON struct {
	Type        string      `json:"type"`
	Coordinates [][]float64 `json:"coordinates"`
}

type entradaCache struct {
	trazado     domain.Trazado
	vencimiento time.Time
}

// ClienteORS consulta directions/geojson de openrouteservice. Guarda trazados
// válidos por coordenadas y perfil durante un TTL configurable.
type ClienteORS struct {
	url    string
	clave  string
	perfil string
	plazo  time.Duration
	ttl    time.Duration
	http   *http.Client
	mu     sync.Mutex
	cache  map[[4]float64]entradaCache
}

func NuevoClienteORS(baseURL, clave, perfil string, plazo, ttl time.Duration) (*ClienteORS, error) {
	base, err := url.Parse(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if err != nil || base == nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" || base.RawQuery != "" || base.Fragment != "" {
		return nil, errors.New("openrouteservice: URL base inválida")
	}
	if perfil != "driving-car" && perfil != "driving-hgv" {
		return nil, errors.New("openrouteservice: perfil vial inválido")
	}
	if plazo <= 0 || ttl <= 0 {
		return nil, errors.New("openrouteservice: plazo y TTL deben ser positivos")
	}
	return &ClienteORS{
		url:   strings.TrimRight(base.String(), "/") + "/v2/directions/" + perfil + "/geojson",
		clave: strings.TrimSpace(clave), perfil: perfil, plazo: plazo, ttl: ttl,
		http:  &http.Client{Timeout: plazo, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		cache: make(map[[4]float64]entradaCache),
	}, nil
}

func (c *ClienteORS) Generar(ctx context.Context, origen, destino domain.Punto) (domain.Trazado, error) {
	if !origen.Valido() || !destino.Valido() {
		return nil, domain.ErrCoordenadaInvalida
	}
	clave := [4]float64{origen.Longitud, origen.Latitud, destino.Longitud, destino.Latitud}
	c.mu.Lock()
	if entrada, ok := c.cache[clave]; ok && time.Now().Before(entrada.vencimiento) {
		c.mu.Unlock()
		return copiarTrazado(entrada.trazado), nil
	}
	c.mu.Unlock()
	if c.clave == "" {
		return nil, fmt.Errorf("%w: falta ORS_API_KEY", gateway.ErrNoDisponible)
	}
	ctx, cancelar := context.WithTimeout(ctx, c.plazo)
	defer cancelar()
	cuerpo, _ := json.Marshal(map[string]any{"coordinates": [][]float64{
		{origen.Longitud, origen.Latitud},
		{destino.Longitud, destino.Latitud},
	}})
	for intento := 0; intento < 2; intento++ {
		trazado, transitorio, err := c.consultar(ctx, cuerpo)
		if err == nil {
			c.mu.Lock()
			if len(c.cache) >= 1024 {
				// La caché es pequeña y temporal; se vacía para acotar memoria.
				c.cache = make(map[[4]float64]entradaCache)
			}
			c.cache[clave] = entradaCache{trazado: copiarTrazado(trazado), vencimiento: time.Now().Add(c.ttl)}
			c.mu.Unlock()
			return trazado, nil
		}
		if !transitorio || intento == 1 {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("%w: plazo agotado", gateway.ErrNoDisponible)
		case <-time.After(100 * time.Millisecond):
		}
	}
	return nil, gateway.ErrNoDisponible
}

func (c *ClienteORS) consultar(ctx context.Context, cuerpo []byte) (domain.Trazado, bool, error) {
	peticion, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(cuerpo))
	if err != nil {
		return nil, false, fmt.Errorf("%w: petición vial inválida", gateway.ErrNoDisponible)
	}
	peticion.Header.Set("Authorization", c.clave)
	peticion.Header.Set("Content-Type", "application/json")
	peticion.Header.Set("Accept", "application/geo+json")
	respuesta, err := c.http.Do(peticion)
	if err != nil {
		return nil, ctx.Err() == nil, fmt.Errorf("%w: proveedor vial sin respuesta", gateway.ErrNoDisponible)
	}
	defer respuesta.Body.Close()
	if respuesta.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(respuesta.Body, 4096))
		switch respuesta.StatusCode {
		case 404, 422:
			return nil, false, app.ErrSinRutaVial
		case 429, 500, 502, 503, 504:
			return nil, true, fmt.Errorf("%w: proveedor vial respondió %d", gateway.ErrNoDisponible, respuesta.StatusCode)
		default:
			return nil, false, fmt.Errorf("%w: proveedor vial respondió %d", gateway.ErrNoDisponible, respuesta.StatusCode)
		}
	}
	datosCrudos, err := io.ReadAll(io.LimitReader(respuesta.Body, maxRespuesta+1))
	if err != nil || len(datosCrudos) > maxRespuesta {
		return nil, false, fmt.Errorf("%w: respuesta vial demasiado grande o ilegible", gateway.ErrNoDisponible)
	}
	var datos struct {
		Features []struct {
			Geometry trazadoJSON `json:"geometry"`
		} `json:"features"`
	}
	if err := json.Unmarshal(datosCrudos, &datos); err != nil || len(datos.Features) == 0 {
		return nil, false, fmt.Errorf("%w: respuesta vial inválida", gateway.ErrNoDisponible)
	}
	trazado, err := trazadoDominio(datos.Features[0].Geometry)
	if err != nil {
		return nil, false, fmt.Errorf("%w: trazado vial inválido", gateway.ErrNoDisponible)
	}
	return trazado, false, nil
}

func trazadoDominio(t trazadoJSON) (domain.Trazado, error) {
	if t.Type != "LineString" || len(t.Coordinates) < 2 {
		return nil, domain.ErrTrazadoInvalido
	}
	puntos := make([]domain.Punto, 0, len(t.Coordinates))
	for _, posicion := range t.Coordinates {
		if len(posicion) != 2 {
			return nil, domain.ErrTrazadoInvalido
		}
		punto, err := domain.NuevoPunto(posicion[1], posicion[0])
		if err != nil {
			return nil, domain.ErrTrazadoInvalido
		}
		puntos = append(puntos, punto)
	}
	return domain.NuevoTrazado(puntos)
}

func copiarTrazado(original domain.Trazado) domain.Trazado {
	copia := make(domain.Trazado, len(original))
	copy(copia, original)
	return copia
}
