# Escarcha

Vigila la temperatura de contenedores refrigerados aunque pasen horas o semanas sin señal, y avisa si la carga pudo estar en riesgo. Go, MQTT, TimescaleDB y Grafana.

*Monitors refrigerated containers through long signal losses and tells you how long the cargo was, or could have been, out of range.*

[Pruébalo en la página](https://christianivandev.github.io/escarcha/): corta la señal, apaga el frío y mira qué alcanza a saber la oficina.

![Dos discos registradores: en el de la oficina, las horas sin señal están cubiertas de escarcha; en el del contenedor se ve que la temperatura subió](docs/demo.png)

## Qué resuelve

Un monitor que solo dibuja lo que le llega se queda con el último dato bueno. Si el equipo de frío se apaga justo cuando no hay señal, dice «todo en orden».

- **La caja no olvida.** Guarda cada lectura en su disco antes de mandarla y solo la libera cuando la base confirma que ya la tiene. Si se va la luz a media escritura, sigue donde iba.
- **Sin datos no hay veredicto.** Dice cuánto tiempo seguro estuvo fuera de rango y cuánto pudo ser como máximo. Cada lectura atrasada solo puede cerrar ese margen.
- **No molesta de más.** Los deshielos del equipo no disparan avisos, y revisar otra vez lo mismo no los repite.
- **Dice cuándo pasó y cuándo se supo.** Son dos horas distintas, y en un reclamo importan las dos.

## Cómo está armado

```
sensor → caja (diario en disco) ⇄ servidor MQTT ⇄ receptor → TimescaleDB → Grafana
                                                      └→ aviso por HTTP
```

| Carpeta | Qué hace |
| --- | --- |
| `juicio` | Decide si hubo riesgo. No importa en qué orden lleguen las lecturas ni si se repiten. |
| `diario` | Archivo en disco con suma de comprobación por lectura. |
| `caja` | Manda lo que falta y espera la confirmación. |
| `receptor`, `almacen` | Guardan, confirman, juzgan y avisan. |
| `demo` | La página. Usa `juicio` y `aviso` compilados a WebAssembly. |

El porqué de cada elección está en [DECISIONES.md](DECISIONES.md).

## Correrlo

Necesita Docker. Copia `.env.example` a `.env`, pon las claves y levanta todo con tres viajes de ejemplo:

```sh
cp .env.example .env
./demostracion.sh
```

El tablero queda en `http://127.0.0.1:3000`:

![Tablero de Grafana: la caja 1 en rango, la 2 con una falla de casi ocho horas y la 3 sin datos](docs/tablero.png)

La caja 3 empieza sin señal; para devolvérsela:

```sh
docker compose --profile sin-senal up -d caja-3
```

Con un sensor de verdad, cualquier programa que escriba «entrada regreso» en cada línea sirve:

```sh
leer-sensor | ESCARCHA_CLAVE=... caja -id caja-4 -mqtt mqtts://mi-servidor:8883 -datos /var/lib/escarcha
```

Los avisos se mandan por `POST` a `ESCARCHA_AVISAR_A`. Si la respuesta falla se repiten, siempre con el mismo `Idempotency-Key`.

## Pruebas

```sh
go test ./...                     # las de base de datos necesitan ESCARCHA_DSN
cd demo && npm ci && npm test && npm run build && npm run navegador
```

La principal pone a medir tres cajas a la vez, 4,500 lecturas en total, mientras les corta la señal, apaga el servidor MQTT sin dejarle memoria y reinicia el receptor. Al final tiene que estar cada lectura una sola vez, y el resultado debe ser el mismo que si nada hubiera fallado.

## Límites

- Confía en el reloj de la caja. El tablero enseña cuánto se adelanta o se atrasa, pero no lo corrige.
- Mide el aire, no el producto. Los límites de los ejemplos no son una recomendación para ninguna carga.
- El `compose.yaml` es para una sola máquina y no trae TLS. Antes de abrirlo a internet hay que ponérselo.
- Se ofrece sin garantía. No lo uses como única forma de decidir si un alimento o una medicina se puede consumir.

## Licencia

MIT. TimescaleDB y Grafana se usan como servicios aparte, cada uno con su propia licencia.
