#!/bin/sh
set -eu

PORT="${PORT:-10000}"
export ADDR="0.0.0.0:${PORT}"
export WEB_DIR="/app/web"
export MEDIA_DIR="${MEDIA_DIR:-/tmp/swimming-media}"

if [ -z "${APP_ORIGIN:-}" ]; then
  if [ -n "${RENDER_EXTERNAL_URL:-}" ]; then
    export APP_ORIGIN="${RENDER_EXTERNAL_URL%/}"
  else
    export APP_ORIGIN="http://localhost:${PORT}"
  fi
fi

mkdir -p "${MEDIA_DIR}"
/app/swimming-migrate

if [ "${AUTO_SEED_DEMO:-false}" = "true" ]; then
  ALLOW_DEMO_SEED=true /app/swimming-seed -school
  ALLOW_DEMO_SEED=true /app/swimming-seed -change-history
fi

exec /app/swimming-api
