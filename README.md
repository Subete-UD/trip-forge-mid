# trip-forge-mid

API MID del grupo A (Súbete, Rutas y conductores). Busca las rutas que de verdad le sirven a un pasajero, las ordena y da prioridad a los conductores confiables, y arma el panel del conductor. No tiene base de datos: pide las rutas al CRUD por HTTP.

Lenguaje y framework HTTP del grupo: **Go 1.27 y chi v5**.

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

## Instalación y ejecución

Instala Go 1.27. Ejecuta `go mod download` para descargar `github.com/go-chi/chi/v5`, la dependencia directa que implementa el enrutamiento HTTP y los middleware. [Dependencias y versiones](go.mod)

Copia [`.env.example`](.env.example) a `.env` y configura las URLs del CRUD de rutas y de reputación. Para generar trazados, define `ORS_API_KEY` y mantén `ORS_URL=https://api.heigit.org/openrouteservice` como en el ejemplo. El binario Go lee el entorno del proceso. En Bash, exporta las asignaciones con `set -a; source ./.env; set +a` o define las variables en tu shell.

```bash
go mod download
go run ./cmd/rutas-mid
# En otra terminal
curl --fail http://127.0.0.1:8082/health
```

```bash
docker build -t rutas-mid .
docker run --rm -p 127.0.0.1:8082:8082 --env-file .env rutas-mid
```

Para ejecutar el MID junto con el CRUD, MongoDB y un simulador de reputación, usa Docker Compose. [Instrucciones de integración local](https://github.com/Subete-UD/trip-forge-infra)

## Pruebas

```bash
go vet ./...
go test ./...
go test -race ./...
npx --yes @apidevtools/swagger-cli@4.0.4 validate api/rutas-mid.openapi.yaml
```

Las pruebas cubren cercanía y sentido del trazado, ranking, exclusión por reputación, ocupación del panel y errores de las dependencias. Los tests de openrouteservice usan un servidor HTTP simulado. En Windows, `-race` necesita cgo y un compilador C compatible.

`internal/arquitectura_test.go` corre en `go test ./...` y falla si `domain` o `app` importan algo distinto de la biblioteca estándar (y `domain`, en el caso de `app`), o importan `os` o `net/http`, o si un adaptador importa a otro (salvo `gateway`, la base HTTP compartida). Su prueba de sí mismo comprueba cada regla con importaciones de ejemplo.

El pipeline ejecuta Go, valida OpenAPI y construye y prueba la imagen al abrir o actualizar un PR. Al fusionarlo en `main`, inicia el despliegue y comprueba `/health`. [Workflow de CI y despliegue](.github/workflows/go.yml)

## Integración con el clúster

Este MID es parte del **Grupo A (Rutas y conductores)** del clúster Súbete. Se integra con:

- **CRUD de Rutas** (Grupo A): consulta `GET /rutas` para obtener candidatas a la búsqueda y las rutas del panel.
- **MID de Pasajeros y reputación** (Grupo B): consulta `GET /perfiles/{id}/puntaje` para calcular el ranking y excluir conductores `en_observacion`.

La consulta a reputación cumple la integración temática de Súbete. El requisito general de consumir dos CRUD queda pendiente de validación con el docente: la segunda dependencia del MID es un servicio de reputación que calcula el puntaje. [Arquitectura y flujo del clúster](https://github.com/Subete-UD/Cluster-Subete-viajes-compartidos/blob/main/GATEWAY.md#arquitectura-y-flujo)

## API de tercero openrouteservice

| Aspecto | Configuración |
| --- | --- |
| Proveedor y operación | HeiGIT, `POST /v2/directions/{profile}/geojson`. Devuelve un trazado vial GeoJSON entre dos puntos. [Documentación de la API](https://giscience.github.io/openrouteservice/api-reference/) |
| Elección | El perfil `driving-car` calcula recorridos sobre la red vial. Su `LineString` permite medir la cercanía y el sentido de una ruta publicada con la misma representación GeoJSON que usa el CRUD. |
| Costo y límites | Plan Standard gratuito. Directions admite 2000 solicitudes por ventana de 24 horas y 40 por ventana móvil de 60 segundos. [Cuotas del proveedor](https://giscience.github.io/openrouteservice/frequently-asked-questions.html#when-and-how-does-my-quota-reset) |
| Autenticación | El MID envía la clave de HeiGIT en `Authorization`. En desarrollo se carga desde `ORS_API_KEY`. En producción se configura como secreto de `production-runtime`. [Cuenta y clave](https://account.heigit.org/) |
| Condiciones de uso | La clave se usa del lado del servidor. Al mostrar trazados generados, incluye la atribución a openrouteservice, HeiGIT y OpenStreetMap contributors, y sigue las condiciones del proveedor. [Condiciones de HeiGIT](https://account.heigit.org/) |
| Control de llamadas | Plazo total de 4000 ms, hasta un reintento ante fallas transitorias y caché en memoria de resultados exitosos durante 3600 s. |
| Degradación | Ante una caída y sin resultado en caché, la generación devuelve `503`. Si el proveedor no encuentra un trayecto, devuelve `422`. La búsqueda y el panel usan trazados almacenados. [Contrato OpenAPI](api/rutas-mid.openapi.yaml) |
| Pruebas | El servidor HTTP simulado comprueba cabeceras, reintento, caché, plazo y errores del proveedor. [Pruebas del cliente](internal/adapters/ors/cliente_test.go) |

## Variables de entorno

| Variable | Para qué |
| --- | --- |
| `HTTP_ADDR` | Dirección de escucha (`127.0.0.1:8082`; la imagen de Docker usa `:8082`) |
| `RUTAS_CRUD_URL`, `RUTAS_TOKEN` | CRUD de rutas y su token |
| `REPUTACION_URL`, `REPUTACION_TOKEN` | Servicio de reputación del grupo B |
| `RADIO_M` | Radio de cercanía (800 m) |
| `RUTAS_TIMEOUT_MS`, `REPUTACION_TIMEOUT_MS` | Plazos de las dependencias (3000 y 2000 ms) |
| `REPUTACION_CONCURRENCIA` | Máximo de consultas de puntaje simultáneas por búsqueda (4) |
| `ORS_URL`, `ORS_API_KEY` | URL base de openrouteservice y clave del proveedor |
| `ORS_PROFILE`, `ORS_TIMEOUT_MS`, `ORS_CACHE_TTL_S` | Perfil vial (`driving-car`), plazo total (4000 ms) y duración de caché (3600 s) |
| `GATEWAY_SECRET` | Valor esperado en `X-Gateway-Secret`. Puede quedar vacío en desarrollo aislado. |
| `CORS_ORIGINS` | Orígenes autorizados para el visor local, separados por comas |
| `GATEWAY_URL`, `RUTAS_CLIENT_ID`, `RUTAS_CLIENT_SECRET`, `REPUTACION_CLIENT_ID`, `REPUTACION_CLIENT_SECRET` | Llamadas por el gateway con `client_credentials` |
| `TOKEN_TIMEOUT_MS` | Plazo de la petición de token al gateway (3000 ms). Cada cliente necesita su secreto y `GATEWAY_URL`. Si los IDs de Rutas y Reputación coinciden, Reputación puede reutilizar `RUTAS_CLIENT_SECRET`. |

## Alcances del gateway

Con `GATEWAY_URL` y las credenciales de cliente definidas, el MID pide un token al gateway (`POST {GATEWAY_URL}/token`) por cada dependencia y lo renueva una sola vez ante un 401. `RUTAS_CRUD_URL` y `REPUTACION_URL` deben apuntar al gateway en ese modo; sin credenciales se usan los tokens estáticos `RUTAS_TOKEN`/`REPUTACION_TOKEN`.

Alcances que el MID solicita (los mínimos por operación):

| Dependencia | Alcance | Operación que lo usa |
| --- | --- | --- |
| CRUD de rutas | `rutas:leer` | `GET /rutas` (búsqueda y panel) |
| Pasajeros y reputación | `perfiles:leer` | `GET /perfiles/{id}/puntaje` |

El gateway ya otorga al client ID del MID de Rutas los alcances `rutas:leer` y `perfiles:leer`: el contrato del MID los declara y la configuración local del clúster (`compose.local.yaml`) los asigna a `rutas-mid`.

## Equipo y aportes

| Integrante | Aportes al MID | PRs propios y revisiones |
| --- | --- | --- |
| Jhojan Aragón (`@Jhojan98`) | Despliegue a ECS, cabecera compartida con KrakenD y reutilización de la credencial para reputación. | [Despliegue #45](https://github.com/Subete-UD/trip-forge-mid/pull/45), [cabecera #46](https://github.com/Subete-UD/trip-forge-mid/pull/46), [credenciales #47](https://github.com/Subete-UD/trip-forge-mid/pull/47), [revisión de #48](https://github.com/Subete-UD/trip-forge-mid/pull/48) |
| Yader Quiroga (`@YeyoDev99`) | Búsqueda de rutas compatibles, panel del conductor, integración con openrouteservice y consumo de servicios por el gateway. | [Búsqueda y panel #22](https://github.com/Subete-UD/trip-forge-mid/pull/22), [proveedor vial #25](https://github.com/Subete-UD/trip-forge-mid/pull/25), [gateway y contrato #27](https://github.com/Subete-UD/trip-forge-mid/pull/27), [revisión de #46](https://github.com/Subete-UD/trip-forge-mid/pull/46) |
| Kevin Emmanuel Tovar Lizarazo (`@kevintovar01`) | Prueba de humo de la imagen, configuración de credenciales y pruebas de arquitectura. | [Docker y prueba de humo #37](https://github.com/Subete-UD/trip-forge-mid/pull/37), [credenciales #40](https://github.com/Subete-UD/trip-forge-mid/pull/40), [arquitectura #42](https://github.com/Subete-UD/trip-forge-mid/pull/42), [revisión de #45](https://github.com/Subete-UD/trip-forge-mid/pull/45) |

El grupo usa Scrumban con un límite de dos tareas en curso por persona. La regla de trabajo es enlazar el issue en cada PR con `Closes #N`. La rama `main` exige una aprobación y los controles `tarea`, `verify`, `image` y `sin-coautor`. [Tablero](https://github.com/orgs/Subete-UD/projects/2) · [Ejemplo de PR revisado y enlazado](https://github.com/Subete-UD/trip-forge-mid/pull/45)

## Despliegue en AWS

Amazon ECS Express Mode ejecuta el contenedor en Fargate y proporciona una URL HTTPS pública para el servicio. Las imágenes de ECS se publican en Amazon ECR. También se publican en GHCR para el Compose del proyecto. Las credenciales temporales de GitHub Actions se obtienen por OIDC en el entorno `production-runtime`.

ECS Express Mode permite ejecutar una tarea Fargate dimensionada para la demostración con HTTPS y comprobaciones de salud administradas.

- [Gateway KrakenD en Azure](https://subete-gateway.agreeablepebble-3a7f22fc.mexicocentral.azurecontainerapps.io/__health)
- [Salud del MID a través del gateway](https://subete-gateway.agreeablepebble-3a7f22fc.mexicocentral.azurecontainerapps.io/rutas-mid/health)
- [Salud del MID en ECS](https://ru-5b26aae610af4a57b75390162662463e.ecs.us-east-1.on.aws/health)
- [Ejecución del despliegue con prueba de humo](https://github.com/Subete-UD/trip-forge-mid/actions/runs/46767923913)

- Al abrir o actualizar un PR hacia `main`, Actions valida Go y OpenAPI, ejecuta las pruebas y construye la imagen.
- Al fusionarlo, Actions inicia automáticamente el despliegue desde `main`. El job publica la imagen con el SHA fusionado, actualiza `rutas-mid` en ECS y comprueba que `/health` devuelva HTTP 200.

En GitHub, abre **Settings → Environments → production-runtime**. Guarda los valores normales en **Variables** y las credenciales en **Secrets**. Cada despliegue aplica los valores gestionados y actualiza los parámetros cifrados de AWS cuando cambian. La revisión de ECS guarda las referencias de SSM. Las claves opcionales se activan con la configuración correspondiente.

- Variables gestionadas: `HTTP_ADDR`, `RUTAS_CRUD_URL`, `REPUTACION_URL`, `ORS_URL`, `CORS_ORIGINS`, `GATEWAY_URL`, `RUTAS_CLIENT_ID`, `REPUTACION_CLIENT_ID`.
- Secretos gestionados: `ORS_API_KEY`, `RUTAS_CLIENT_SECRET`, `REPUTACION_CLIENT_SECRET`.

El MID conserva la referencia al `GATEWAY_SECRET` que sincroniza el pipeline del CRUD. Para usar KrakenD, configura `GATEWAY_URL`, `RUTAS_CRUD_URL` con el prefijo `/rutas-crud` y `REPUTACION_URL` con el prefijo `/puntaje-y-calificaciones`. El cliente de Rutas requiere `rutas:leer` y el de Reputación, `perfiles:leer`.
