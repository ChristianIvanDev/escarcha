#!/bin/sh
# Las claves llegan por variables y se guardan cifradas solo dentro del contenedor.
set -eu
# Cada variable CLAVE_CAJA_n da de alta a la caja-n con su propia clave.
: > /tmp/claves
chmod 600 /tmp/claves
mosquitto_passwd -b /tmp/claves receptor "$CLAVE_RECEPTOR"
env | grep '^CLAVE_CAJA_' | while IFS='=' read -r nombre clave; do
  mosquitto_passwd -b /tmp/claves "caja-${nombre#CLAVE_CAJA_}" "$clave"
done
cp /config/permisos.acl /tmp/permisos.acl
chmod 600 /tmp/permisos.acl
chown mosquitto:mosquitto /tmp/claves /tmp/permisos.acl /mosquitto/data
exec mosquitto -c /config/mosquitto.conf
