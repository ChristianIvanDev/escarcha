#!/bin/bash
# Grafana entra con un usuario que solo puede leer.
set -e
psql -v ON_ERROR_STOP=1 -v clave="$CLAVE_LECTOR" -U postgres <<'SQL'
CREATE ROLE lector LOGIN PASSWORD :'clave';
ALTER ROLE lector SET statement_timeout = '15s';
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT ON TABLES TO lector;
SQL
