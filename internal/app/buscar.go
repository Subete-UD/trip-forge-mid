// Package app contiene los casos de uso del MID de rutas.
//
// No habla con HTTP ni con MongoDB: obtiene rutas del CRUD y reputación de
// Pasajeros y reputación mediante los puertos BuscadorRutas y
// ConsultorReputacion. La geometría y el orden viven en internal/domain, de
// modo que las reglas se prueban con dobles sin HTTP.
package app

import (
	"context"
	"errors"
	"log"
	"math"
	"sync"
	"time"

	"github.com/Subete-UD/trip-forge-mid/internal/domain"
)

const (
	// RadioDefectoM es el radio de caminata acordado para la demo.
	RadioDefectoM = 800
	// ConcurrenciaDefecto limita las consultas simultáneas de reputación.
	ConcurrenciaDefecto = 4
)

// Opciones configura el radio y la concurrencia del servicio. Los ceros usan
// los valores por defecto.
type Opciones struct {
	RadioM       float64
	Concurrencia int
}

// Busqueda es la entrada ya validada de GET /rutas/compatibles.
type Busqueda struct {
	Origen  domain.Punto
	Destino domain.Punto
	Desde   time.Time
	Hasta   time.Time
}

// Coincidencia es un item de la búsqueda. El transporte le pone forma JSON.
type Coincidencia struct {
	Ruta              domain.Ruta
	DistanciaOrigenM  float64
	DistanciaDestinoM float64
	Puntaje           float64
	PuntajeConductor  float64
	Insignia          domain.Insignia
}

// ResultadoBusqueda es la respuesta completa de GET /rutas/compatibles.
type ResultadoBusqueda struct {
	Items  []Coincidencia
	RadioM float64
}

// RutaConOcupacion agrega los cupos comprometidos a una ruta del panel.
type RutaConOcupacion struct {
	Ruta     domain.Ruta
	Ocupados int
}

// Panel es la respuesta de GET /conductores/{id}/panel. Los campos opcionales
// se copian del perfil cuando el proveedor los informa.
type Panel struct {
	ConductorID         string
	Puntaje             float64
	Insignia            domain.Insignia
	ViajesCompletados   *int
	TasaCancelacion     *float64
	TotalCalificaciones *int
	Rutas               []RutaConOcupacion
}

// Servicio implementa las dos operaciones del MID.
type Servicio struct {
	rutas        BuscadorRutas
	reputacion   ConsultorReputacion
	radioM       float64
	concurrencia int
}

// NuevoServicio valida las dependencias y aplica los valores por defecto.
func NuevoServicio(rutas BuscadorRutas, reputacion ConsultorReputacion, opciones Opciones) (*Servicio, error) {
	if rutas == nil {
		return nil, errors.New("mid: falta el cliente de rutas")
	}
	if reputacion == nil {
		return nil, errors.New("mid: falta el cliente de reputación")
	}
	radio := opciones.RadioM
	if radio == 0 {
		radio = RadioDefectoM
	}
	if math.IsNaN(radio) || math.IsInf(radio, 0) || radio < 0 {
		return nil, errors.New("mid: RADIO_M debe ser positivo")
	}
	concurrencia := opciones.Concurrencia
	if concurrencia == 0 {
		concurrencia = ConcurrenciaDefecto
	}
	if concurrencia < 1 {
		return nil, errors.New("mid: REPUTACION_CONCURRENCIA debe ser mayor que cero")
	}
	return &Servicio{
		rutas:        rutas,
		reputacion:   reputacion,
		radioM:       radio,
		concurrencia: concurrencia,
	}, nil
}

// candidato es una ruta que ya pasó los filtros geográficos y todavía no tiene
// reputación.
type candidato struct {
	ruta              domain.Ruta
	distanciaOrigenM  float64
	distanciaDestinoM float64
}

// Buscar aplica los filtros geográficos y de sentido, consulta la reputación
// una vez por conductor y devuelve las coincidencias ordenadas.
func (s *Servicio) Buscar(ctx context.Context, busqueda Busqueda) (ResultadoBusqueda, error) {
	desde := busqueda.Desde.UTC()
	hasta := busqueda.Hasta.UTC()
	encontradas, err := s.rutas.ListarTodas(ctx, FiltroRutas{
		Estado: domain.Abierta,
		Desde:  &desde,
		Hasta:  &hasta,
	})
	if err != nil {
		return ResultadoBusqueda{}, &ErrorDependencia{Servicio: ServicioRutas, Err: err}
	}

	candidatas := make([]candidato, 0, len(encontradas))
	porID := make(map[string]domain.Ruta, len(encontradas))
	vistos := make(map[string]struct{}, len(encontradas))
	for _, ruta := range encontradas {
		if _, repetida := vistos[ruta.ID]; repetida {
			continue
		}
		vistos[ruta.ID] = struct{}{}
		// Preselección defensiva: el CRUD ya filtra por estado, pero el MID no
		// confía en un inventario que llegue incompleto o inconsistente.
		if ruta.Estado != domain.Abierta || ruta.CuposDisponibles < 1 || ruta.ConductorID == "" {
			continue
		}
		if ruta.Salida.Before(desde) || ruta.Salida.After(hasta) {
			continue
		}
		evaluacion, compatible, err := domain.Evaluar(busqueda.Origen, busqueda.Destino, ruta.Trazado, s.radioM)
		if err != nil {
			log.Printf("mid: se descarta la ruta %q en la evaluación geográfica request_id=%q",
				ruta.ID, RequestIDDe(ctx))
			continue
		}
		if !compatible {
			continue
		}
		porID[ruta.ID] = ruta
		candidatas = append(candidatas, candidato{
			ruta:              ruta,
			distanciaOrigenM:  evaluacion.Origen.DistanciaM,
			distanciaDestinoM: evaluacion.Destino.DistanciaM,
		})
	}

	if len(candidatas) == 0 {
		return ResultadoBusqueda{Items: []Coincidencia{}, RadioM: s.radioM}, nil
	}

	conductores := conductoresDistintos(candidatas)
	reputaciones, err := s.consultarReputaciones(ctx, conductores)
	if err != nil {
		return ResultadoBusqueda{}, err
	}

	ordenadas := make([]domain.Candidato, 0, len(candidatas))
	for _, candidata := range candidatas {
		reputacion, existe := reputaciones[candidata.ruta.ConductorID]
		if !existe {
			// El perfil respondió 404; la inconsistencia ya quedó registrada.
			continue
		}
		ordenadas = append(ordenadas,
			domain.NuevoCandidato(candidata.ruta.ID,
				candidata.distanciaOrigenM, candidata.distanciaDestinoM,
				reputacion.Puntaje, reputacion.Insignia))
	}
	domain.OrdenarCandidatos(ordenadas)

	items := make([]Coincidencia, 0, len(ordenadas))
	for _, candidato := range ordenadas {
		if !candidato.Elegible() {
			continue
		}
		items = append(items, Coincidencia{
			Ruta:              porID[candidato.RutaID],
			DistanciaOrigenM:  candidato.DistanciaOrigenM,
			DistanciaDestinoM: candidato.DistanciaDestinoM,
			Puntaje:           candidato.Puntaje,
			PuntajeConductor:  candidato.PuntajeConductor,
			Insignia:          candidato.Insignia,
		})
	}
	return ResultadoBusqueda{Items: items, RadioM: s.radioM}, nil
}

// consultarReputaciones consulta una vez por conductor con concurrencia
// acotada. Un 404 omite al conductor; cualquier otro fallo aborta la búsqueda
// para no devolver un ranking incompleto.
func (s *Servicio) consultarReputaciones(ctx context.Context, conductores []string) (map[string]domain.Reputacion, error) {
	type resultado struct {
		reputacion domain.Reputacion
	}
	resultados := make(map[string]resultado, len(conductores))

	semaforo := make(chan struct{}, s.concurrencia)
	var espera sync.WaitGroup
	var mutex sync.Mutex
	var fallo error

	for _, conductor := range conductores {
		espera.Add(1)
		go func(conductor string) {
			defer espera.Done()
			semaforo <- struct{}{}
			defer func() { <-semaforo }()

			reputacion, err := s.reputacion.Puntaje(ctx, conductor)

			mutex.Lock()
			defer mutex.Unlock()
			switch {
			case err == nil:
				resultados[conductor] = resultado{reputacion: reputacion}
			case errors.Is(err, ErrPerfilNoEncontrado):
				log.Printf("mid: reputación sin perfil conductor=%q request_id=%q",
					conductor, RequestIDDe(ctx))
			default:
				if fallo == nil {
					fallo = err
				}
			}
		}(conductor)
	}
	espera.Wait()

	if fallo != nil {
		return nil, &ErrorDependencia{Servicio: ServicioReputacion, Err: fallo}
	}
	salida := make(map[string]domain.Reputacion, len(resultados))
	for conductor, valor := range resultados {
		salida[conductor] = valor.reputacion
	}
	return salida, nil
}

func conductoresDistintos(candidatas []candidato) []string {
	vistos := make(map[string]struct{}, len(candidatas))
	conductores := make([]string, 0, len(candidatas))
	for _, candidata := range candidatas {
		conductor := candidata.ruta.ConductorID
		if _, repetido := vistos[conductor]; repetido {
			continue
		}
		vistos[conductor] = struct{}{}
		conductores = append(conductores, conductor)
	}
	return conductores
}
