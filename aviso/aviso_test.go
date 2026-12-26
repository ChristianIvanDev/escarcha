package aviso

import (
	"strings"
	"testing"
	"time"

	"github.com/ChristianIvanDev/escarcha/juicio"
)

var regla = juicio.Regla{Minima: 2, Maxima: 8, Tolerancia: 1800, Cada: 300}

// contar pasa lecturas de cinco minutos una por una y junta los avisos.
// '.' en rango, 'C' calor, 'F' frío. Con llega=false la lectura se queda en la caja hasta que vuelva la señal.
func contar(serie string, sinSenal func(i int) bool) (avisos []string) {
	var ls, espera []juicio.Lectura
	var antes juicio.Resultado
	for i, c := range serie {
		l := juicio.Lectura{Hora: int64(i) * 300, Suministro: 4, Retorno: 5}
		switch c {
		case 'C':
			l.Retorno = 12
		case 'F':
			l.Suministro = 0
		}
		espera = append(espera, l)
		if !sinSenal(i) {
			ls, espera = append(ls, espera...), nil
		}
		// Se revisa unos segundos después, así que siempre hay un hueco chico al final.
		ahora := juicio.Evaluar(ls, regla, 0, int64(i+1)*300+20)
		if a := Comparar(antes, ahora, regla, time.UTC); a != nil {
			avisos = append(avisos, string(a.Estado)+": "+a.Texto)
		}
		antes = ahora
	}
	return avisos
}

func TestAvisos(t *testing.T) {
	nunca := func(int) bool { return false }
	entre := func(a, b int) func(int) bool { return func(i int) bool { return i >= a && i < b } }
	casos := []struct {
		nombre, serie string
		sinSenal      func(int) bool
		quiero        []string
	}{
		{"deshielos", "......CCCC..........CCCC........", nunca, nil},
		{"excursión en vivo", "....CCCCCCCCC.................", nunca, []string{"riesgo: La carga estuvo arriba de la máxima desde las 00:20 del 01/01. Van 30 min seguros", "riesgo: Volvió a estar en rango a las 01:05 del 01/01. Estuvo 45 min fuera."}},
		{"por frío", "....FFFFFFF", nunca, []string{"abajo de la mínima"}},
		{"sin señal, sin problema", "..............................", entre(5, 20), []string{"duda: No hay lecturas desde las 00:25", "bien: Llegaron las lecturas que faltaban"}},
		{"la falla pasó sin señal", "........CCCCCCCC..............", entre(5, 20), []string{"duda:", "riesgo: La carga estuvo arriba de la máxima desde las 00:40", "riesgo: Volvió a estar en rango a las 01:20"}},
		{"se pierde la señal después de una excursión", "CCCCCCCC......................", entre(8, 20), []string{"riesgo: La carga", "riesgo: Otra vez no hay lecturas, desde las 00:40", "riesgo: Llegaron las lecturas que faltaban: estuvo 40 min fuera"}},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			tengo := contar(c.serie, c.sinSenal)
			if len(tengo) != len(c.quiero) {
				t.Fatalf("%q", tengo)
			}
			for i := range tengo {
				if !strings.Contains(tengo[i], c.quiero[i]) {
					t.Errorf("%q no dice %q", tengo[i], c.quiero[i])
				}
			}
		})
	}
	if Duracion(3600) != "1 h" || Duracion(12000) != "3 h 20 min" || Duracion(59) != "0 min" {
		t.Error("mal la duración")
	}
}
