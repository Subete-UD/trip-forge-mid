package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Subete-UD/trip-forge-mid/internal/app"
)

var (
	ErrCredenciales      = errors.New("credenciales inválidas")
	ErrPermisoDenegado   = errors.New("permiso denegado")
	ErrRespuestaInvalida = errors.New("respuesta inválida")
)

const (
	cabeceraSecret    = "X-Cluster-Secret"
	cabeceraAuth      = "Authorization"
	cabeceraReqID     = "X-Request-Id"
	cabeceraContentTy = "Content-Type"
	cabeceraAccept    = "Accept"
)

// MaxRespuesta es el tamaño máximo que se lee de una respuesta de un vecino: 4 MiB.
// Una página de 100 rutas con trazados largos o una respuesta de openrouteservice
// pesan decenas de KB a varios MB; por encima de este tope la respuesta se rechaza
// en lugar de truncarla.
const MaxRespuesta = 4 << 20

// ClienteBase es el cliente HTTP compartido para todas las dependencias.
type ClienteBase struct {
	nombre    string
	baseURL   string
	plazo     time.Duration
	secreto   string
	token     string
	proveedor *ProveedorToken
	http      *http.Client
}

// NuevoClienteBase construye el cliente base. secreto y token son opcionales:
// si están vacíos no se envían las cabeceras correspondientes.
func NuevoClienteBase(nombre, baseURL string, plazo time.Duration, secreto, token string) (*ClienteBase, error) {
	base, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || base == nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("%s: la URL es inválida", nombre)
	}
	if base.Scheme != "http" && base.Scheme != "https" {
		return nil, fmt.Errorf("%s: la URL debe usar http o https", nombre)
	}
	if plazo <= 0 {
		return nil, fmt.Errorf("%s: el plazo debe ser positivo", nombre)
	}
	return &ClienteBase{
		nombre:  nombre,
		baseURL: strings.TrimRight(base.String(), "/"),
		plazo:   plazo,
		secreto: strings.TrimSpace(secreto),
		token:   strings.TrimSpace(token),
		http: &http.Client{
			Timeout: plazo,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// UsarProveedorToken reemplaza el token estático por un proveedor dinámico.
func (c *ClienteBase) UsarProveedorToken(proveedor *ProveedorToken) {
	c.proveedor = proveedor
}

// Obtener hace una petición GET con reintento limitado ante errores de red/5xx.
// Reintenta solo una vez con espera de 100ms, nunca ante 4xx. El plazo del cliente es el total
// de la consulta, reintento incluido, y una solicitud cancelada no espera la pausa.
func (c *ClienteBase) Obtener(ctx context.Context, ruta string, consulta url.Values, objetivo any) (int, error) {
	ctx, cancelar := context.WithTimeout(ctx, c.plazo)
	defer cancelar()
	intentos := 0
	for {
		intentos++
		estado, err := c.pedir(ctx, http.MethodGet, ruta, consulta, nil, objetivo)
		if err == nil {
			return estado, nil
		}
		// 401 con proveedor: renovar y reintentar una vez
		if errors.Is(err, ErrCredenciales) && c.proveedor != nil && intentos == 1 {
			_, _ = c.proveedor.Renovar(ctx)
			continue
		}
		// 403: no reintentar nunca
		if errors.Is(err, ErrPermisoDenegado) {
			return estado, err
		}
		// Solo reintenta GET ante errores de red/5xx/timeout, máximo una vez
		if intentos == 1 && c.esRetrable(estado, err) {
			select {
			case <-time.After(100 * time.Millisecond):
				continue
			case <-ctx.Done():
				return estado, fmt.Errorf("%w: %s no respondió a tiempo", ErrNoDisponible, c.nombre)
			}
		}
		return estado, err
	}
}

// esRetrable decide si un error es recuperable: red, timeout o 5xx.
// Nunca reintentar 4xx (excepto 401 manejado por el proveedor) ni una
// respuesta 200 con JSON inválido.
func (c *ClienteBase) esRetrable(estado int, err error) bool {
	if err == nil || !errors.Is(err, ErrNoDisponible) {
		return false
	}
	if estado == 0 {
		// Fallo de red o plazo agotado: no hubo estado HTTP.
		return true
	}
	return estado >= 500 && estado <= 599
}

// pedir ejecuta una sola petición HTTP sin reintento.
func (c *ClienteBase) pedir(ctx context.Context, metodo, ruta string, consulta url.Values, cuerpo io.Reader, objetivo any) (int, error) {
	ctx, cancelar := context.WithTimeout(ctx, c.plazo)
	defer cancelar()

	fullURL := c.baseURL + ruta
	if consulta != nil && len(consulta) > 0 {
		fullURL += "?" + consulta.Encode()
	}

	peticion, err := http.NewRequestWithContext(ctx, metodo, fullURL, cuerpo)
	if err != nil {
		return 0, fmt.Errorf("%w: no se pudo construir la petición", ErrNoDisponible)
	}

	if c.secreto != "" {
		peticion.Header.Set(cabeceraSecret, c.secreto)
	}
	if c.token != "" {
		peticion.Header.Set(cabeceraAuth, "Bearer "+c.token)
	}
	if c.proveedor != nil {
		token, err := c.proveedor.Token(ctx)
		if err != nil {
			return 0, err
		}
		peticion.Header.Set(cabeceraAuth, "Bearer "+token)
	}
	if id := app.RequestIDDe(ctx); id != "" {
		peticion.Header.Set(cabeceraReqID, id)
	}
	if cuerpo != nil {
		peticion.Header.Set(cabeceraContentTy, "application/json")
	}
	peticion.Header.Set(cabeceraAccept, "application/json")

	respuesta, err := c.http.Do(peticion)
	if err != nil {
		return 0, fmt.Errorf("%w: %s no respondió", ErrNoDisponible, c.nombre)
	}
	defer respuesta.Body.Close()

	// Leer el cuerpo siempre para que la conexión se reutilice
	cuerpoRespuesta, err := io.ReadAll(io.LimitReader(respuesta.Body, MaxRespuesta+1))
	if err != nil {
		return respuesta.StatusCode, fmt.Errorf("%w: no se pudo leer la respuesta de %s", ErrNoDisponible, c.nombre)
	}
	if len(cuerpoRespuesta) > MaxRespuesta {
		return respuesta.StatusCode, fmt.Errorf("%w: la respuesta de %s supera el tope de %d bytes", ErrRespuestaInvalida, c.nombre, MaxRespuesta)
	}

	// Interpretar errores HTTP
	switch respuesta.StatusCode {
	case http.StatusUnauthorized:
		if c.proveedor != nil {
			return respuesta.StatusCode, ErrCredenciales
		}
		return respuesta.StatusCode, fmt.Errorf("%w: %s respondió 401", ErrNoDisponible, c.nombre)
	case http.StatusForbidden:
		return respuesta.StatusCode, ErrPermisoDenegado
	case http.StatusOK:
		if objetivo != nil {
			if err := json.Unmarshal(cuerpoRespuesta, objetivo); err != nil {
				return respuesta.StatusCode, fmt.Errorf("%w: respuesta JSON inválida de %s", ErrRespuestaInvalida, c.nombre)
			}
		}
		return respuesta.StatusCode, nil
	case http.StatusNotFound, http.StatusBadRequest:
		// Devolver el estado sin error para que el cliente específico pueda interpretarlo
		return respuesta.StatusCode, nil
	default:
		return respuesta.StatusCode, fmt.Errorf("%w: %s respondió %d", ErrNoDisponible, c.nombre, respuesta.StatusCode)
	}
}
