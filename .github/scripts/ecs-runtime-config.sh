#!/usr/bin/env bash
set -euo pipefail

account="$1"
base="/subete/rutas"
arn_prefix="arn:aws:ssm:${AWS_REGION}:$account:parameter"
container="$(cat)"
secret_refs='[]'
secret_versions='{}'

require_config() {
  local key
  for key in "$@"; do
    if [[ -z "${!key:-}" ]]; then
      echo "::error::Falta configurar $key en production-runtime." >&2
      exit 1
    fi
  done
}

sync_secret() {
  local key="$1" path="$base/$2" value="${!1}" previous version=""
  if previous="$(aws ssm get-parameter --name "$path" --with-decryption \
      --query Parameter --output json 2>&1)"; then
    if SSM_INPUT_VALUE="$value" jq -e '.Value == env.SSM_INPUT_VALUE' <<< "$previous" >/dev/null; then
      version="$(jq -er '.Version' <<< "$previous")"
    fi
  elif [[ "$previous" != *ParameterNotFound* ]]; then
    echo "::error::No se pudo leer el parámetro $path." >&2
    return 1
  fi

  if [[ -z "${version:-}" ]]; then
    version="$(SSM_INPUT_VALUE="$value" jq -n --arg path "$path" \
      '{Name:$path, Value:env.SSM_INPUT_VALUE, Type:"SecureString", Overwrite:true}' \
      | aws ssm put-parameter --cli-input-json file:///dev/stdin --query Version --output text)"
  fi
  [[ "$version" =~ ^[1-9][0-9]*$ ]]
  secret_refs="$(jq -c --arg key "$key" --arg arn "$arn_prefix$path" \
    '. + [{name:$key,valueFrom:$arn}]' <<< "$secret_refs")"
  secret_versions="$(jq -c --arg key "$key" --arg version "$version" \
    '. + {($key):$version}' <<< "$secret_versions")"
}

managed_env=(HTTP_ADDR RUTAS_CRUD_URL REPUTACION_URL ORS_URL CORS_ORIGINS GATEWAY_URL RUTAS_CLIENT_ID REPUTACION_CLIENT_ID)
managed_secrets=(ORS_API_KEY RUTAS_CLIENT_SECRET REPUTACION_CLIENT_SECRET)
require_config HTTP_ADDR RUTAS_CRUD_URL
if [[ -n "${GATEWAY_URL:-}" ]]; then
  require_config REPUTACION_URL RUTAS_CLIENT_ID RUTAS_CLIENT_SECRET REPUTACION_CLIENT_ID
  if [[ "$REPUTACION_CLIENT_ID" != "$RUTAS_CLIENT_ID" ]]; then
    require_config REPUTACION_CLIENT_SECRET
  fi
  gateway_base="${GATEWAY_URL%/}"
  if [[ "$RUTAS_CRUD_URL" != "$gateway_base/"* || "$REPUTACION_URL" != "$gateway_base/"* ]]; then
    echo '::error::Las URLs del CRUD y de reputación deben apuntar al gateway configurado.' >&2
    exit 1
  fi
else
  unset RUTAS_CLIENT_ID REPUTACION_CLIENT_ID
fi

if [[ -n "${ORS_API_KEY:-}" ]]; then
  sync_secret ORS_API_KEY ors-api-key
fi
if [[ -n "${GATEWAY_URL:-}" ]]; then
  sync_secret RUTAS_CLIENT_SECRET mid-rutas-client-secret
  if [[ "$REPUTACION_CLIENT_ID" != "$RUTAS_CLIENT_ID" ]]; then
    sync_secret REPUTACION_CLIENT_SECRET mid-reputacion-client-secret
  fi
fi


# Una rotación desde el CRUD también debe reemplazar las tareas del MID.
shared_version="$(aws ssm get-parameter --name "$base/gateway-secret" --no-with-decryption \
  --query Parameter.Version --output text)"
[[ "$shared_version" =~ ^[1-9][0-9]*$ ]]
secret_versions="$(jq -c --arg version "$shared_version" \
  '. + {GATEWAY_SECRET:$version}' <<< "$secret_versions")"

env_keys="$(jq -cn --args '$ARGS.positional' "${managed_env[@]}" SSM_PARAMETER_VERSIONS)"
secret_keys="$(jq -cn --args '$ARGS.positional' "${managed_secrets[@]}")"

# La versión se guarda como metadato no sensible para desplegar también una rotación
# cuando el digest de la imagen se mantiene.
jq -ce --argjson env_keys "$env_keys" --argjson secret_keys "$secret_keys" \
  --argjson refs "$secret_refs" --arg versions "$secret_versions" '
  .environment = (
    [(.environment // [])[] | select(.name as $name | $env_keys | index($name) | not)]
    + [$env_keys[] as $name | env[$name] | select(. != null and . != "") | {name:$name,value:.}]
    + [{name:"SSM_PARAMETER_VERSIONS",value:$versions}]
    | sort_by(.name)
  )
  | .secrets = (
    [(.secrets // [])[] | select(.name as $name | $secret_keys | index($name) | not)]
    + $refs | sort_by(.name)
  )' <<< "$container"
