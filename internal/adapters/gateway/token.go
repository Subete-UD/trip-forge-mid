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
	"sync"
	"time"

	"github.com/Subete-UD/trip-forge-mid/internal/app"
)

const (
	margenToken       = 30 * time.Second
	maxRespuesta      = 4 << 10
	cabeceraRequestID = "X-Request-Id"
)

var (
	ErrNoDisponible = errors.New("servicio no disponible")
)

// ProveedorToken obtiene y cachea tokens del gateway con Client Credentials.
//
// Es seguro para uso concurrente: las renovaciones se serializan para que una
// ráfaga de 401 no dispare una petición por cada llamada en vuelo. El token y
// el secreto nunca se registran ni se incluyen en errores.
type ProveedorToken struct {
	url          string
	clientID     string
	clientSecret string
	plazo        time.Duration
	alcances     []string
	http         *http.Client

	mu     sync.Mutex
	token  string
	vence  time.Time
	fetchM sync.Mutex
}

// NuevoProveedorToken construye el proveedor apuntando a {gatewayURL}/token.
// La ruta es provisional y debe confirmarse con el líder del gateway. plazo
// limita cada petición al endpoint de token.
func NuevoProveedorToken(gatewayURL, clientID, clientSecret string, plazo time.Duration, alcances ...string) (*ProveedorToken, error) {
	base, err := url.Parse(strings.TrimSpace(gatewayURL))
	if err != nil || base == nil || base.Scheme == "" || base.Host == "" {
		return nil, errors.New("token: la URL del gateway es inválida")
	}
	if base.Scheme != "http" && base.Scheme != "https" {
		return nil, errors.New("token: la URL del gateway debe usar http o https")
	}
	if strings.TrimSpace(clientID) == "" || strings.TrimSpace(clientSecret) == "" {
		return nil, errors.New("token: client_id y client_secret son obligatorios")
	}
	if plazo <= 0 {
		return nil, errors.New("token: el plazo debe ser positivo")
	}
	return &ProveedorToken{
		url:          strings.TrimRight(base.String(), "/") + "/token",
		clientID:     strings.TrimSpace(clientID),
		clientSecret: strings.TrimSpace(clientSecret),
		plazo:        plazo,
		alcances:     alcances,
		http: &http.Client{
			Timeout: plazo,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// Token devuelve el token vigente, renovándolo si venció o está por vencer.
func (p *ProveedorToken) Token(ctx context.Context) (string, error) {
	p.mu.Lock()
	vigente := p.token != "" && time.Now().Add(margenToken).Before(p.vence)
	cacheado := p.token
	p.mu.Unlock()
	if vigente {
		return cacheado, nil
	}
	return p.renovar(ctx)
}

// Renovar fuerza una petición nueva al endpoint de token. Se usa cuando una
// dependencia responde 401: el token cacheado pudo ser revocado antes de su
// vencimiento. Las renovaciones concurrentes se serializan.
func (p *ProveedorToken) Renovar(ctx context.Context) (string, error) {
	return p.renovarForzado(ctx)
}

func (p *ProveedorToken) renovar(ctx context.Context) (string, error) {
	p.fetchM.Lock()
	defer p.fetchM.Unlock()
	// Otro consumidor pudo renovar mientras tanto: se reutiliza si sigue
	// vigente, así una ráfaga de llamadas comparte una sola petición.
	p.mu.Lock()
	vigente := p.token != "" && time.Now().Add(margenToken).Before(p.vence)
	cacheado := p.token
	p.mu.Unlock()
	if vigente {
		return cacheado, nil
	}
	return p.pedir(ctx)
}

func (p *ProveedorToken) renovarForzado(ctx context.Context) (string, error) {
	p.fetchM.Lock()
	defer p.fetchM.Unlock()
	return p.pedir(ctx)
}

func (p *ProveedorToken) pedir(ctx context.Context) (string, error) {
	ctx, cancelar := context.WithTimeout(ctx, p.plazo)
	defer cancelar()

	cuerpo := url.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {p.clientID},
		"client_secret": {p.clientSecret},
	}
	if len(p.alcances) > 0 {
		cuerpo.Set("scope", strings.Join(p.alcances, " "))
	}
	peticion, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, strings.NewReader(cuerpo.Encode()))
	if err != nil {
		return "", fmt.Errorf("%w: no se pudo construir la petición de token", ErrNoDisponible)
	}
	peticion.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	peticion.Header.Set("Accept", "application/json")
	if id := app.RequestIDDe(ctx); id != "" {
		peticion.Header.Set(cabeceraRequestID, id)
	}

	respuesta, err := p.http.Do(peticion)
	if err != nil {
		return "", fmt.Errorf("%w: el gateway no respondió la petición de token", ErrNoDisponible)
	}
	defer respuesta.Body.Close()

	if respuesta.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(respuesta.Body, 4<<10))
		return "", fmt.Errorf("%w: el gateway respondió %d al pedir el token", ErrNoDisponible, respuesta.StatusCode)
	}

	datos, err := io.ReadAll(io.LimitReader(respuesta.Body, maxRespuesta+1))
	if err != nil || len(datos) > maxRespuesta {
		return "", fmt.Errorf("%w: no se pudo leer la respuesta del token", ErrNoDisponible)
	}
	var emitido struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(datos, &emitido); err != nil || emitido.AccessToken == "" {
		return "", fmt.Errorf("%w: el gateway devolvió un token inválido", ErrNoDisponible)
	}
	// Sin expires_in se asume el mínimo prudente; un valor no positivo no
	// puede cachearse, así que el token se vuelve a pedir en cada llamada.
	vigencia := time.Duration(emitido.ExpiresIn) * time.Second
	if vigencia <= 0 {
		vigencia = margenToken
	}
	vence := time.Now().Add(vigencia)
	p.mu.Lock()
	p.token = emitido.AccessToken
	p.vence = vence
	p.mu.Unlock()
	return emitido.AccessToken, nil
}
