# Infraestructura de Rutas MID

Estado comprobado el **1 de diciembre de 2026**, hora de Bogotá.

Rutas MID consulta y ordena rutas compatibles, arma el panel del conductor y genera trazados viales. Ejecuta un contenedor Go en AWS. Consulta al CRUD y a reputación por medio de KrakenD, que corre en Azure Container Apps, y usa openrouteservice para obtener geometrías.

## Recursos

| Componente | Configuración |
| --- | --- |
| Cómputo de la API | Servicio `rutas-mid` en ECS Express Mode, clúster `ejemplo`, región `us-east-1`. AWS Fargate Linux x86_64 con 0,25 vCPU y 512 MiB por tarea. |
| Capacidad | Mínimo y máximo de una tarea en operación. ECS usa un despliegue gradual y una alarma de reversión para cambios de revisión. |
| Entrada | URL HTTPS de ECS sobre un Application Load Balancer público compartido con CRUD, en `us-east-1a` y `us-east-1b`. El contenedor escucha en `:8082` y el balanceador comprueba `/health`. |
| Imágenes | Repositorio privado `rutas-mid` de Amazon ECR con etiquetas inmutables y escaneo al publicar. |
| Logs | CloudWatch Logs en `/aws/ecs/ejemplo/rutas-mid-5d52`, con siete días de retención. |
| Datos | Los datos de rutas provienen del CRUD. El caché de trazados vive en la memoria de la tarea del MID. |

## Peticiones y credenciales de servicio

| Flujo | Configuración |
| --- | --- |
| Cliente hacia Rutas MID | KrakenD valida el JWT por operación y añade `X-Cluster-Secret` al reenviar a ECS. |
| MID hacia CRUD | El MID pide un JWT en `GATEWAY_URL/token` con `client_credentials` y alcance `rutas:leer`. Consulta la base `GATEWAY_URL/rutas-crud`. |
| MID hacia reputación | El MID pide un JWT con alcance `perfiles:leer` y consulta la base `GATEWAY_URL/puntaje-y-calificaciones`. |
| CRUD hacia trazados | La operación `POST /rutas-mid/interno/trazados` del gateway exige el alcance `rutas:trazados`. El MID usa `ORS_API_KEY` para consultar openrouteservice. |

Los IDs de cliente para CRUD y reputación coinciden en la configuración observada. En ese modo el MID reutiliza `RUTAS_CLIENT_SECRET` para pedir tokens con ambos alcances. Si los IDs son distintos, el pipeline requiere un secreto de reputación propio.

## Valores que usa el contenedor

| Nombre | Uso |
| --- | --- |
| `HTTP_ADDR` | Dirección de escucha `:8082`. |
| `GATEWAY_URL` | URL base HTTPS de KrakenD en Azure. |
| `RUTAS_CRUD_URL` | URL de Rutas CRUD en KrakenD. |
| `REPUTACION_URL` | URL de reputación en KrakenD. |
| `RUTAS_CLIENT_ID`, `REPUTACION_CLIENT_ID` | Identidades OAuth2 para solicitar los JWT. |
| `ORS_URL` | URL base del proveedor openrouteservice. |
| `SSM_PARAMETER_VERSIONS` | Metadato generado por el pipeline a partir de las versiones de SSM, incluida la del secreto compartido. |

El workflow también admite `CORS_ORIGINS`. La revisión observada usa la configuración por defecto de ese valor. Las opciones de desarrollo se describen en [`.env.example`](../.env.example).

| Secreto | Origen |
| --- | --- |
| `GATEWAY_SECRET` | `/subete/rutas/gateway-secret`, administrado por el pipeline del CRUD. |
| `ORS_API_KEY` | Secret de `production-runtime`, sincronizado a `/subete/rutas/ors-api-key`. |
| `RUTAS_CLIENT_SECRET` | Secret de `production-runtime`, sincronizado a `/subete/rutas/mid-rutas-client-secret`. |
| `REPUTACION_CLIENT_SECRET` | Secret para un cliente de reputación distinto. El pipeline lo sincroniza a `/subete/rutas/mid-reputacion-client-secret` cuando corresponde. |

Al rotar el secreto compartido, aplica el cambio en el gateway y en el CRUD, luego despliega el MID para actualizar su tarea con el mismo valor.

## Despliegue y configuración

1. Al abrir o actualizar un PR a `main`, GitHub Actions valida formato, contrato OpenAPI, pruebas y construcción del contenedor.
2. Un PR cerrado y fusionado a `main` inicia automáticamente una ejecución de despliegue desde esa rama. El job de `workflow_dispatch` comprueba que el PR indicado esté fusionado y que su commit coincida con `main`.
3. La ejecución usa el entorno protegido `production-runtime` y asume mediante OIDC el rol de despliegue del servicio. Publica la imagen etiquetada por commit en ECR y conserva las etiquetas en GHCR para Docker Compose.
4. El job sincroniza los secretos gestionados con AWS Systems Manager Parameter Store. La revisión de ECS recibe referencias a parámetros `SecureString`. Usa el digest de la imagen y las versiones de los parámetros para detectar cambios, espera la revisión y comprueba que `/health` devuelva `200`.

En GitHub, los valores normales se editan en **Settings → Environments → production-runtime → Variables**. Las credenciales se editan en **Environment secrets**. Las variables `AWS_REGION`, `AWS_ROLE_ARN`, `ECS_SERVICE_ARN` y `ECS_HEALTH_URL` sirven al workflow. Para aplicar un cambio de configuración, usa el siguiente merge o ejecuta el mismo workflow desde `main` con el número del último PR fusionado.

El rol `subete-rutas-ecs-infrastructure` permite que ECS administre el ingreso y el escalado. El rol de ejecución `subete-rutas-ecs-execution` permite a las tareas descargar imágenes de ECR, enviar logs y leer los parámetros autorizados. Cada rol de despliegue limita la publicación de imágenes y las actualizaciones a su servicio. [Workflow de despliegue](https://github.com/Subete-UD/trip-forge-mid/blob/main/.github/workflows/go.yml) · [ECS Express Mode](https://docs.aws.amazon.com/AmazonECS/latest/developerguide/express-service-overview.html) · [Referencias a Parameter Store en ECS](https://docs.aws.amazon.com/AmazonECS/latest/developerguide/secrets-envvar-ssm-paramstore.html)

## Operación

En **ECS → Clusters → ejemplo → Services**, abre el servicio para consultar su URL pública, las revisiones y los eventos. Usa las URLs del gateway para la integración y las URLs de ECS para diagnosticar el backend. El `/health` directo es público. Las operaciones de negocio directas requieren `X-Cluster-Secret`.

Los scripts `Detener-Rutas-AWS.ps1` e `Iniciar-Rutas-AWS.ps1` de la raíz del proyecto compartido pausan o restauran ambos servicios y la EC2 de MongoDB. La pausa mantiene el volumen EBS y el balanceador. Antes de ejecutarla, espera a que termine cualquier despliegue en curso.

Estos comandos consultan el servicio y los logs mediante AWS CLI.

```powershell
aws ecs describe-services --region us-east-1 --cluster ejemplo --services rutas-mid
aws logs tail /aws/ecs/ejemplo/rutas-mid-5d52 --region us-east-1 --since 30m
```

## Verificación del estado

- `GET /health` directo en ECS y `GET /rutas-mid/health` por el gateway devolvieron `200`.
- El emisor devolvió `200` para `rutas:leer` y `perfiles:leer`. La consulta autenticada al CRUD devolvió `200`.
- La consulta autenticada a reputación respondió `503`. La salud de ECS y la emisión de JWT siguen funcionando. La búsqueda y el panel pueden fallar si necesitan esa dependencia.
- El despliegue observado terminó con estado `SUCCESSFUL` y la prueba de humo devolvió `200`. [Ejecución de GitHub Actions](https://github.com/Subete-UD/trip-forge-mid/actions/runs/46767923913)
