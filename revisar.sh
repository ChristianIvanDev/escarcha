#!/usr/bin/env bash
# Espera a que los viajes lleguen al estado pedido. Uso: ./revisar.sh "bien riesgo duda"
set -euo pipefail
sql() { docker compose exec -T base psql -U postgres -Atc "$1"; }
for _ in $(seq 60); do
  tengo=$(sql "SELECT string_agg(resultado->>'estado', ' ' ORDER BY id) FROM viajes")
  # Al ponerse al día no deben quedar huecos: cada caja tiene todo lo que ha numerado.
  huecos=$(sql "SELECT coalesce(sum(s.guardado - (SELECT count(*) FROM lecturas l WHERE l.caja = s.caja AND l.serie = s.serie)), 0) + (SELECT count(*) FROM viajes v JOIN series s USING (caja) WHERE (v.resultado->>'sin_datos')::int > 900) FROM series s")
  if [ "$tengo" = "$1" ] && [ "$huecos" = 0 ]; then
    sql "SELECT v.caja, v.resultado->>'estado', (v.resultado->>'fuera_min')::int / 60 || ' a ' || (v.resultado->>'fuera_max')::int / 60 || ' min', (SELECT count(*) || ' lecturas' FROM lecturas l WHERE l.caja = v.caja) FROM viajes v ORDER BY id"
    sql "SELECT to_char(supo, 'HH24:MI'), texto FROM avisos ORDER BY id"
    exit 0
  fi
  sleep 2
done
echo "los viajes quedaron en «$tengo» y debían quedar en «$1»; huecos: $huecos"
exit 1
