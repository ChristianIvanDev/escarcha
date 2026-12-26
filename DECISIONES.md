# Decisiones

## La confirmación viene de la base, no del servidor MQTT

MQTT confirma que *el servidor* recibió el mensaje. Si ese servidor se reinicia sin memoria, lo confirmado se pierde. Al probarlo así, con la misma tanda de fallas llegaron 744 de 1,500 lecturas de una caja.

Por eso el receptor publica hasta qué lectura ya guardó, después de que la transacción quedó en la base. La caja no libera nada antes de eso. Lo demás puede fallar.

## Repetir es barato, perder no

La caja vuelve a mandar todo lo que no se ha confirmado. Cada lectura lleva la serie de su memoria y un número, y esa es su llave en la base: si llega dos veces, choca consigo misma.

Solo se confirma sin saltos. Si un lote llega adelantado se guarda, pero la confirmación se queda donde estaba y la caja manda lo que falta.

## Pocos mensajes en camino

La caja deja hasta cuatro lotes sin confirmar y espera. Antes no tenía ese tope: al ponerse al día mandaba cientos de mensajes chicos, el receptor soltaba los que no le cabían y había que esperar al reintento. Con el tope, lo que se junta mientras espera sale en un solo lote.

## Se juzga todo el viaje cada vez

Con lecturas atrasadas, llevar la cuenta sobre la marcha obliga a deshacerla. Volver a leer el viaje completo da siempre el mismo resultado, sin importar el orden. Un mes a cinco minutos son menos de 9,000 lecturas.

## Un mínimo y un máximo en vez de un «sí» o un «no»

El mínimo suma las excursiones seguras. El máximo supone lo peor de cada hueco junto con lo que lo rodea: diez minutos de calor antes de un hueco de veinte ya pudieron ser una excursión de treinta. Las pruebas revisan que la verdad nunca quede fuera de ese margen y que ninguna lectura nueva lo abra.

## Dos sensores, dos límites

El aire que regresa es el más caliente y se compara con la máxima. El que entra es el más frío y se compara con la mínima. Con uno solo se escapa la mitad de los problemas.

## Un registro por lectura, del mismo tamaño

El diario pudo ser SQLite. Un archivo de registros iguales con suma de comprobación no agrega dependencias, y su recuperación se puede probar completa: hay una prueba que corta el archivo en cada byte posible.

## El resumen por hora mira 60 días atrás

TimescaleDB solo recalcula la ventana que se le pide. Con una ventana de un día, lo que un contenedor manda al llegar a puerto nunca aparecería en la gráfica.

## Qué hace falta para usarlo en serio

TLS, una clave por caja que se pueda cambiar a distancia y corregir el reloj con la hora del receptor. Está fuera de lo que este proyecto quiere mostrar.
