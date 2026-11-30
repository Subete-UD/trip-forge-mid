# trip-forge-mid

API MID del grupo A (Súbete, Rutas y conductores). Busca las rutas que de verdad le sirven a un pasajero, las ordena y da prioridad a los conductores confiables, y arma el panel del conductor. No tiene base de datos: pide las rutas al CRUD por HTTP.

> **Estado:** se está separando del monorepo `trip-forge`. El diagrama es la arquitectura objetivo; el avance está en el [tablero](https://github.com/orgs/Subete-UD/projects/2).

## Arquitectura

![Arquitectura hexagonal del MID de búsqueda](docs/arquitectura.svg)

Las dependencias apuntan hacia adentro: `adapters` usa `app`, `app` usa `domain`. Los puertos (`BuscadorRutas`, `ConsultorReputacion`, `ProveedorVial`) los declara `app`. El MID no importa nada del CRUD: el adaptador `rutascrud` traduce el JSON del CRUD a los tipos propios de `domain`. Un test de arquitectura falla si `domain` importa HTTP o clientes.

## Endpoints

| Método y ruta | Qué hace | Historia |
| --- | --- | --- |
| `GET /rutas/compatibles` | Rutas cercanas, en el mismo sentido y ordenadas | R-HU4, R-HU5 |
| `GET /conductores/{id}/panel` | Rutas del conductor, ocupación, puntaje e insignia | R-HU6 |
| `POST /interno/trazados` | Genera el trazado con openrouteservice (lo llama el CRUD) | |
| `GET /health` | Estado | |

Si la reputación no responde, la búsqueda devuelve `503`. Contrato completo en [`api/rutas-mid.openapi.yaml`](api/rutas-mid.openapi.yaml). Coordenadas como `[longitud, latitud]`.

## Ejecutar y probar

```bash
go test -race ./...
go run ./cmd/rutas-mid     # escucha en :8082
```

Para levantarlo junto con el CRUD, Mongo y un stub de reputación, usa [trip-forge-infra](https://github.com/Subete-UD/trip-forge-infra).

## Variables de entorno

| Variable | Para qué |
| --- | --- |
| `HTTP_ADDR` | Dirección de escucha (`:8082`) |
| `RUTAS_CRUD_URL`, `RUTAS_TOKEN` | CRUD de rutas y su token |
| `REPUTACION_URL`, `REPUTACION_TOKEN` | Servicio de reputación del grupo B |
| `RADIO_M` | Radio de cercanía en metros |
| `ORS_URL`, `ORS_API_KEY` | openrouteservice (sin clave, solo falla la generación de trazados) |
| `GATEWAY_SECRET` | Valor esperado en `X-Cluster-Secret` |

## Equipo

Mantiene Yader Quiroga (`@YeyoDev99`). Revisa Kevin Tovar (`@kevintovar01`). Todo cambio entra por PR que enlaza una tarea (`Closes #N`).
