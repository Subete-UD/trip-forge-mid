# trip-forge-mid

API MID del grupo A (Súbete, Rutas y conductores). Busca las rutas que de verdad le sirven a un pasajero, las ordena y da prioridad a los conductores confiables, y arma el panel del conductor. No tiene base de datos: pide las rutas al CRUD por HTTP.

> **Estado:** implementación hexagonal completa con búsqueda, panel, integración con reputación y generación de trazados. El avance histórico está en el [tablero](https://github.com/orgs/Subete-UD/projects/2).

## Arquitectura

![Arquitectura hexagonal del MID de búsqueda](docs/arquitectura.svg)

Las dependencias apuntan hacia adentro: `adapters` usa `app`, `app` usa `domain`. Los puertos (`BuscadorRutas`, `ConsultorReputacion`, `ProveedorVial`) los declara `app`. El MID no importa nada del CRUD: el adaptador `rutascrud` traduce el JSON del CRUD a los tipos propios de `domain`. Un test de arquitectura falla si `domain` importa HTTP o clientes.

Infraestructura, despliegue y variables: [docs/infraestructura.md](docs/infraestructura.md).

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
go run ./cmd/rutas-mid     # escucha en 127.0.0.1:8082

# o como imagen (multi-stage, distroless, nonroot)
docker build -t rutas-mid .
docker run --rm -p 8082:8082 --env-file .env rutas-mid
```

`internal/arquitectura_test.go` corre en `go test ./...` y falla si `domain` o `app` importan algo distinto de la biblioteca estándar (y `domain`, en el caso de `app`), o importan `os` o `net/http`, o si un adaptador importa a otro (salvo `gateway`, la base HTTP compartida). Su prueba de sí mismo comprueba cada regla con importaciones de ejemplo.

Para levantarlo junto con el CRUD, Mongo y un stub de reputación, usa [trip-forge-infra](https://github.com/Subete-UD/trip-forge-infra).

## Integración con el clúster

Este MID es parte del **Grupo A (Rutas y conductores)** del clúster Súbete. Se integra con:

- **Pasajeros y reputación** (Grupo B): consulta `GET /perfiles/{id}/puntaje` para calcular ranking y excluir conductores `en_observacion`.
- **Reservas** (Grupo C): sus reservas consultan rutas de este grupo y descuenta cupos con `PATCH /rutas/{id}/cupos`.

Ver [arquitectura del clúster completo](https://github.com/Subete-UD/trip-forge-infra/blob/main/docs/arquitectura-cluster.svg) y [matriz de integraciones](https://github.com/Subete-UD/trip-forge-infra#matriz-de-integraciones) para detalles.

## Variables de entorno

| Variable | Para qué |
| --- | --- |
| `HTTP_ADDR` | Dirección de escucha (`127.0.0.1:8082`; la imagen de Docker usa `:8082`) |
| `RUTAS_CRUD_URL`, `RUTAS_TOKEN` | CRUD de rutas y su token |
| `REPUTACION_URL`, `REPUTACION_TOKEN` | Servicio de reputación del grupo B |
| `RADIO_M` | Radio de cercanía en metros |
| `ORS_URL`, `ORS_API_KEY` | openrouteservice (sin clave, solo falla la generación de trazados) |
| `GATEWAY_SECRET` | Valor esperado en `X-Gateway-Secret` |
| `GATEWAY_URL`, `RUTAS_CLIENT_ID`, `RUTAS_CLIENT_SECRET`, `REPUTACION_CLIENT_ID`, `REPUTACION_CLIENT_SECRET` | Llamadas por el gateway con `client_credentials` |
| `TOKEN_TIMEOUT_MS` | Plazo de la petición de token al gateway (`3000`). Un id sin su secreto, o un par sin `GATEWAY_URL`, impide el arranque |

## Alcances del gateway

Con `GATEWAY_URL` y las credenciales de cliente definidas, el MID pide un token al gateway (`POST {GATEWAY_URL}/token`) por cada dependencia y lo renueva una sola vez ante un 401. `RUTAS_CRUD_URL` y `REPUTACION_URL` deben apuntar al gateway en ese modo; sin credenciales se usan los tokens estáticos `RUTAS_TOKEN`/`REPUTACION_TOKEN`.

Alcances que el MID solicita (los mínimos por operación):

| Dependencia | Alcance | Operación que lo usa |
| --- | --- | --- |
| CRUD de rutas | `rutas:leer` | `GET /rutas` (búsqueda y panel) |
| Pasajeros y reputación | `perfiles:leer` | `GET /perfiles/{id}/puntaje` |

El gateway ya otorga al client ID del MID de Rutas los alcances `rutas:leer` y `perfiles:leer`: el contrato del MID los declara y la configuración local del clúster (`compose.local.yaml`) los asigna a `rutas-mid`.

## Equipo

Mantiene Yader Quiroga (`@YeyoDev99`). Revisa Kevin Tovar (`@kevintovar01`). Todo cambio entra por PR que enlaza una tarea (`Closes #N`).

## Despliegue en AWS

Amazon ECS Express Mode ejecuta el contenedor en Fargate y proporciona una URL HTTPS pública para el servicio. Las imágenes de ECS se publican en Amazon ECR. También se publican en GHCR para el Compose del proyecto. Las credenciales temporales de GitHub Actions se obtienen por OIDC en el entorno `production-runtime`.

- Al abrir o actualizar un PR hacia `main`, Actions valida Go y OpenAPI, ejecuta las pruebas y construye la imagen.
- Al fusionarlo, Actions inicia automáticamente el despliegue desde `main`. El job publica la imagen con el SHA fusionado, actualiza `rutas-mid` en ECS y comprueba que `/health` devuelva HTTP 200.

En GitHub, abre **Settings → Environments → production-runtime**. Guarda los valores normales en **Variables** y las credenciales en **Secrets**. Cada despliegue aplica los valores gestionados y actualiza los parámetros cifrados de AWS cuando cambian. La revisión de ECS guarda las referencias de SSM. Las claves opcionales se activan con la configuración correspondiente.

- Variables gestionadas: `HTTP_ADDR`, `RUTAS_CRUD_URL`, `REPUTACION_URL`, `ORS_URL`, `CORS_ORIGINS`, `GATEWAY_URL`, `RUTAS_CLIENT_ID`, `REPUTACION_CLIENT_ID`.
- Secretos gestionados: `ORS_API_KEY`, `RUTAS_CLIENT_SECRET`, `REPUTACION_CLIENT_SECRET`.

El MID conserva la referencia al `GATEWAY_SECRET` que sincroniza el pipeline de CRUD. Para activar KrakenD, define `GATEWAY_URL`, las URLs de CRUD y reputación bajo esa base y los dos pares de credenciales. El token de CRUD requiere `rutas:leer` y el de reputación, `perfiles:leer`.
