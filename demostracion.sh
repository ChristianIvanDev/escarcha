#!/usr/bin/env bash
# Levanta todo con tres viajes de ejemplo. La caja 3 se queda sin señal a propósito.
set -euo pipefail
cd "$(dirname "$0")"
docker compose up -d --wait base mqtt receptor grafana
for viaje in "caja-1 Lechuga" "caja-2 Aguacate" "caja-3 Fresa"; do
  read -r caja carga <<< "$viaje"
  docker compose exec -T receptor receptor viaje -caja "$caja" -carga "$carga" -minima 2 -maxima 8 -hace 48h
done
docker compose up -d caja-1 caja-2
echo 'Tablero: http://127.0.0.1:3000 (usuario admin, clave CLAVE_GRAFANA de tu .env)'
echo 'Para devolverle la señal a la caja 3: docker compose --profile sin-senal up -d caja-3'
