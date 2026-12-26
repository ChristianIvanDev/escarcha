#!/usr/bin/env bash
# PostgreSQL para Windows sin instalarlo: usa los binarios que baja npm y guarda la base en .datos/.
# No trae TimescaleDB; las pruebas que lo necesitan corren en GitHub.
# Uso, desde Git Bash:  ./postgres-local.sh start   |   ./postgres-local.sh stop
set -euo pipefail
cd "$(dirname "$0")"
bin=demo/node_modules/@embedded-postgres/windows-x64/native/bin
if [ ! -d .datos/pg ]; then
  mkdir -p .datos
  "$bin/initdb.exe" -D .datos/pg -U postgres -A trust -E UTF8 --locale=C > .datos/initdb.log
  printf "listen_addresses = '127.0.0.1'\nport = 5474\n" >> .datos/pg/postgresql.conf
fi
"$bin/pg_ctl.exe" -D .datos/pg -w -l .datos/servidor.log "${1:-start}" < /dev/null > /dev/null
echo "host=127.0.0.1 port=5474 user=postgres"
