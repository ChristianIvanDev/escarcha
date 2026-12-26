#!/usr/bin/env bash
# La caja 1 intenta mandar lecturas como si fuera la 2, y alguien sin clave intenta escuchar.
set -euo pipefail
. ./.env
mqtt() { docker compose exec -T mqtt "$@"; }
sql() { docker compose exec -T base psql -U postgres -Atc "$1"; }
falsa='{"serie":"ffffffffffffffff","primera":1,"enviado":1,"lecturas":[[1760000000,5,5]]}'
mqtt mosquitto_pub -V 5 -q 1 -u caja-1 -P "$CLAVE_CAJA_1" -t escarcha/v1/caja-2/lecturas -m "$falsa" || true
mqtt mosquitto_pub -V 5 -q 1 -u caja-1 -P "$CLAVE_CAJA_1" -t escarcha/v1/caja-1/lecturas -m "$falsa"
sleep 3
tengo=$(sql "SELECT string_agg(caja, ' ') FROM series WHERE serie = 'ffffffffffffffff'")
[ "$tengo" = 'caja-1' ] || { echo "llegaron lecturas falsas de: $tengo"; exit 1; }
if mqtt mosquitto_sub -t 'escarcha/#' -W 3; then echo 'dejó entrar sin clave'; exit 1; fi
if docker compose exec -T base psql "postgresql://lector:$CLAVE_LECTOR@127.0.0.1/postgres" -c 'DELETE FROM avisos'; then
  echo 'el usuario de Grafana puede borrar'; exit 1
fi
echo 'permisos en orden'
