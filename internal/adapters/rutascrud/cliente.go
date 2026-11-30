package rutascrud

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"strconv"
	"time"

	"github.com/Subete-UD/trip-forge-mid/internal/adapters/gateway"
	"github.com/Subete-UD/trip-forge-mid/internal/app"
	"github.com/Subete-UD/trip-forge-mid/internal/domain"
)

const (
	LimitePagina  = 100
	MaximoPaginas = 100
)

// PaginaRutas es la respuesta paginada del CRUD ya traducida al dominio.
type PaginaRutas struct {
	Items     []domain.Ruta
	Total     int
	Limit     int
	Offset    int
	recibidos int
}

// ClienteRutas consulta el CRUD de rutas por HTTP.
type ClienteRutas struct {
	base *gateway.ClienteBase
}

// NuevoClienteRutas construye el cliente del CRUD.
func NuevoClienteRutas(baseURL string, plazo time.Duration, secreto, token string) (*ClienteRutas, error) {
	base, err := gateway.NuevoClienteBase("rutas-crud", baseURL, plazo, secreto, token)
	if err != nil {
		return nil, err
	}
	return &ClienteRutas{base: base}, nil
}

// UsarProveedorToken reemplaza el token estático por un proveedor dinámico.
func (c *ClienteRutas) UsarProveedorToken(proveedor *gateway.ProveedorToken) {
	c.base.UsarProveedorToken(proveedor)
}

type paginaCruda struct {
	Items  json.RawMessage `json:"items"`
	Total  *int            `json:"total"`
	Limit  *int            `json:"limit"`
	Offset *int            `json:"offset"`
}

// ListarRutas pide una página de GET /rutas.
func (c *ClienteRutas) ListarRutas(ctx context.Context, filtros app.FiltroRutas) (PaginaRutas, error) {
	var cruda paginaCruda
	estado, err := c.base.Obtener(ctx, "/rutas", consultaRutas(filtros), &cruda)
	if err != nil {
		return PaginaRutas{}, err
	}
	if estado == 400 || estado == 404 {
		return PaginaRutas{}, fmt.Errorf("%w: rutas-crud respondió %d", gateway.ErrRespuestaInvalida, estado)
	}
	if estado != 200 {
		return PaginaRutas{}, fmt.Errorf("%w: rutas-crud respondió %d", gateway.ErrNoDisponible, estado)
	}
	return interpretarPagina(ctx, cruda, filtros.Offset)
}

func interpretarPagina(ctx context.Context, cruda paginaCruda, offsetSolicitado int) (PaginaRutas, error) {
	if len(cruda.Items) == 0 || string(cruda.Items) == "null" {
		return PaginaRutas{}, paginaInvalida("falta items")
	}
	var crudos []rutaJSON
	if err := json.Unmarshal(cruda.Items, &crudos); err != nil || crudos == nil {
		return PaginaRutas{}, paginaInvalida("items no es un arreglo")
	}
	if cruda.Total == nil || cruda.Limit == nil || cruda.Offset == nil {
		return PaginaRutas{}, paginaInvalida("faltan total, limit u offset")
	}
	total, limit, offset := *cruda.Total, *cruda.Limit, *cruda.Offset
	switch {
	case total < 0:
		return PaginaRutas{}, paginaInvalida("total es negativo")
	case limit < 1:
		return PaginaRutas{}, paginaInvalida("limit debe ser positivo")
	case offset < 0:
		return PaginaRutas{}, paginaInvalida("offset es negativo")
	case total < len(crudos):
		return PaginaRutas{}, paginaInvalida("total es menor que la cantidad de items")
	case len(crudos) > limit:
		return PaginaRutas{}, paginaInvalida("hay más items que el limit de la página")
	case offset != offsetSolicitado:
		return PaginaRutas{}, paginaInvalida("offset no coincide con el solicitado")
	}

	items := make([]domain.Ruta, 0, len(crudos))
	for _, crudo := range crudos {
		ruta, err := aDominio(crudo)
		if err != nil {
			// La búsqueda sigue con las demás rutas, pero el descarte no puede ser silencioso.
			log.Printf("mid: se descarta la ruta %q: trazado inválido (%v) request_id=%q", crudo.ID, err, app.RequestIDDe(ctx))
			continue
		}
		items = append(items, ruta)
	}
	return PaginaRutas{Items: items, Total: total, Limit: limit, Offset: offset, recibidos: len(crudos)}, nil
}

func paginaInvalida(motivo string) error {
	return fmt.Errorf("%w: rutas-crud devolvió una página inválida (%s)", gateway.ErrNoDisponible, motivo)
}

// ListarTodas recorre GET /rutas con páginas de 100 hasta cubrir total.
func (c *ClienteRutas) ListarTodas(ctx context.Context, filtros app.FiltroRutas) ([]domain.Ruta, error) {
	filtros.Limit = LimitePagina
	filtros.Offset = 0

	todas := make([]domain.Ruta, 0, LimitePagina)
	vistos := make(map[string]struct{}, LimitePagina)
	for pagina := 1; pagina <= MaximoPaginas; pagina++ {
		resultado, err := c.ListarRutas(ctx, filtros)
		if err != nil {
			return nil, err
		}
		recibidos := resultado.recibidos
		if recibidos == 0 && len(resultado.Items) == 0 {
			if resultado.Total > filtros.Offset {
				return nil, fmt.Errorf("%w: rutas-crud devolvió una página vacía con total %d y offset %d",
					gateway.ErrNoDisponible, resultado.Total, filtros.Offset)
			}
			return todas, nil
		}
		for _, ruta := range resultado.Items {
			if _, repetida := vistos[ruta.ID]; repetida {
				continue
			}
			vistos[ruta.ID] = struct{}{}
			todas = append(todas, ruta)
		}
		filtros.Offset += recibidos
		if resultado.Total <= filtros.Offset {
			return todas, nil
		}
	}
	return nil, fmt.Errorf("%w: rutas-crud superó el tope de %d páginas", gateway.ErrNoDisponible, MaximoPaginas)
}

func consultaRutas(filtros app.FiltroRutas) url.Values {
	valores := url.Values{}
	if filtros.ConductorID != "" {
		valores.Set("conductorId", filtros.ConductorID)
	}
	if filtros.Estado != "" {
		valores.Set("estado", string(filtros.Estado))
	}
	if filtros.Desde != nil {
		valores.Set("desde", filtros.Desde.UTC().Format(time.RFC3339Nano))
	}
	if filtros.Hasta != nil {
		valores.Set("hasta", filtros.Hasta.UTC().Format(time.RFC3339Nano))
	}
	if filtros.Limit > 0 {
		valores.Set("limit", strconv.Itoa(filtros.Limit))
	}
	if filtros.Offset > 0 {
		valores.Set("offset", strconv.Itoa(filtros.Offset))
	}
	return valores
}
