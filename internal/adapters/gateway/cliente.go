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
)

var (
	ErrCredenciales    = errors.New("credenciales inválidas")
	ErrPermisoDenegado = errors.New("permiso denegado")
	ErrRespuestaInvalida = errors.New("respuesta inválida")
)

const (
	cabeceraSecret      = "X-Cluster-Secret"
	cabeceraToken       = "Authorization"
	cabeceraRequestID   = "X-Request-Id"
	cabeceraContentType = "Content-Type"
	cabeceraAccept      = "Accept"
	megabytes           = 1 << 20
)

// ClienteBase es el cliente HTTP compartido para todas las dependencias.
type ClienteBase struct {
	nombre        string
	baseURL       string
	plazo         time.Duration
	secreto       string
	token         string
	proveedor     *ProveedorToken
	http          *http.Client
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
// Reintenta solo una vez con espera de 100ms, nunca ante 4xx.
func (c *ClienteBase) Obtener(ctx context.Context, ruta string, consulta url.Values, objetivo any) (int, error) {
	return c.hacer(ctx, http.MethodGet, ruta, consulta, nil, objetivo)
}

// hacer es el método interno de petición con reintento limitado.
func (c *ClienteBase) hacer(ctx context.Context, metodo, ruta string, consulta url.Values, cuerpo io.Reader, objetivo any) (int, error) {
	intentos := 0
	for {
		intentos++
		estado, err := c.pedir(ctx, metodo, ruta, consulta, cuerpo, objetivo)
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
		if metodo == http.MethodGet && intentos == 1 && c.esRetrable(estado, err) {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		return estado, err
	}
}

// esRetrable decide si un error es recuperable: red, timeout, 502, 503, 504.
// Nunca reintentar 4xx (excepto 401 manejado por el proveedor).
func (c *ClienteBase) esRetrable(estado int, err error) bool {
	if err != nil {
		// Error de red o timeout
		return true
	}
	switch estado {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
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
		peticion.Header.Set(cabeceraToken, "Bearer "+c.token)
	}
	if c.proveedor != nil {
		token, err := c.proveedor.Token(ctx)
		if err != nil {
			return 0, err
		}
		peticion.Header.Set(cabeceraToken, "Bearer "+token)
	}
	if id := requestIDDe(ctx); id != "" {
		peticion.Header.Set(cabeceraRequestID, id)
	}
	if cuerpo != nil {
		peticion.Header.Set(cabeceraContentType, "application/json")
	}
	peticion.Header.Set(cabeceraAccept, "application/json")

	respuesta, err := c.http.Do(peticion)
	if err != nil {
		return 0, fmt.Errorf("%w: %s no respondió", ErrNoDisponible, c.nombre)
	}
	defer respuesta.Body.Close()

	// Leer el cuerpo siempre para que la conexión se reutilice
	// (limitado a megabytes para evitar lecturas infinitas)
	cuerpoRespuesta, err := io.ReadAll(io.LimitReader(respuesta.Body, megabytes))
	if err != nil {
		return respuesta.StatusCode, fmt.Errorf("%w: no se pudo leer la respuesta de %s", ErrNoDisponible, c.nombre)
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

func requestIDDe(ctx context.Context) string {
	if v := ctx.Value("request-id"); v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}
