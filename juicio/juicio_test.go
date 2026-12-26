package juicio

import (
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
)

const minuto = 60

var regla = Regla{Minima: 2, Maxima: 8, Tolerancia: 30 * minuto, Cada: 5 * minuto}

// serie arma lecturas cada 5 minutos: '.' en rango, 'C' calor, 'F' frío, '_' no llegó, '?' sensor mudo.
func serie(s string) (ls []Lectura, hasta int64) {
	for i, c := range s {
		l := Lectura{Hora: int64(i) * regla.Cada, Suministro: 4, Retorno: 5}
		switch c {
		case 'C':
			l.Retorno = 12
		case 'F':
			l.Suministro = -1
		case '?':
			l.Suministro, l.Retorno = math.NaN(), math.NaN()
		case '_':
			continue
		}
		ls = append(ls, l)
	}
	return ls, int64(len(s)) * regla.Cada
}

func TestEvaluar(t *testing.T) {
	casos := []struct {
		nombre, serie string
		estado        Estado
		min, max      int64 // minutos
		excursiones   int
	}{
		{"todo bien", "............", EnRango, 0, 0, 0},
		{"un deshielo corto se tolera", "...CCCCC....", EnRango, 0, 0, 0},
		{"justo la tolerancia ya cuenta", "...CCCCCC...", Riesgo, 30, 30, 1},
		{"también por frío", "..FFFFFFF...", Riesgo, 35, 35, 1},
		{"un hueco corto no preocupa", "...____.....", EnRango, 0, 0, 0},
		{"un hueco largo es duda, no todo bien", "...______...", Duda, 0, 30, 0},
		{"un hueco corto junto a un pico pudo ser excursión", "..CCC___....", Duda, 0, 30, 0},
		{"calor, hueco y calor: se sabe un mínimo y un máximo", "CCCCCC____CC", Riesgo, 30, 60, 1},
		{"dos excursiones", "CCCCCC..FFFFFF", Riesgo, 60, 60, 2},
		{"calor y frío seguidos no se suman", "..CCCCFFFF..", EnRango, 0, 0, 0},
		{"un sensor mudo es lo mismo que no saber", "...??????...", Duda, 0, 30, 0},
		{"si no llega nada no se sabe nada", "____________", Duda, 0, 60, 0},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			ls, hasta := serie(c.serie)
			r := Evaluar(ls, regla, 0, hasta)
			if r.Estado != c.estado || r.FueraMin != c.min*minuto || r.FueraMax != c.max*minuto || len(r.Excursiones) != c.excursiones {
				t.Fatalf("%s: %s, entre %d y %d min, %d excursiones", c.serie, r.Estado, r.FueraMin/minuto, r.FueraMax/minuto, len(r.Excursiones))
			}
		})
	}
}

func alAzar(r *rand.Rand, n int) (ls []Lectura, hasta int64) {
	s := make([]byte, 0, n)
	for len(s) < n {
		c := "..CF?"[r.IntN(5)]
		for k := r.IntN(12); k >= 0 && len(s) < n; k-- {
			s = append(s, c)
		}
	}
	return serie(string(s))
}

// El orden de llegada y los repetidos no cambian nada.
func TestNoImportaElOrden(t *testing.T) {
	for semilla := range uint64(300) {
		r := rand.New(rand.NewPCG(semilla, 1))
		ls, hasta := alAzar(r, 80)
		for i := range ls { // otra caja con el reloj igual: misma hora, otro valor
			if r.IntN(10) == 0 {
				ls = append(ls, Lectura{ls[i].Hora, ls[i].Suministro - 3, ls[i].Retorno + 3})
			}
		}
		quiero := Evaluar(ls, regla, 0, hasta)
		rev := append(append([]Lectura{}, ls...), ls[:len(ls)/2]...)
		r.Shuffle(len(rev), func(i, j int) { rev[i], rev[j] = rev[j], rev[i] })
		if tengo := Evaluar(rev, regla, 0, hasta); !reflect.DeepEqual(tengo, quiero) {
			t.Fatalf("semilla %d:\n%+v\n%+v", semilla, tengo, quiero)
		}
	}
}

// Lo que ya se aseguró no se desmiente: cada lectura que llega solo cierra el margen.
func TestSaberMasSoloCierraElMargen(t *testing.T) {
	for semilla := range uint64(500) {
		r := rand.New(rand.NewPCG(semilla, 2))
		todas, hasta := alAzar(r, 80)
		verdad := Evaluar(todas, regla, 0, hasta)
		orden := r.Perm(len(todas))
		antes := Evaluar(nil, regla, 0, hasta)
		var llegaron []Lectura
		for _, i := range orden {
			llegaron = append(llegaron, todas[i])
			ahora := Evaluar(llegaron, regla, 0, hasta)
			if ahora.FueraMin < antes.FueraMin || ahora.FueraMax > antes.FueraMax || ahora.FueraMin > ahora.FueraMax {
				t.Fatalf("semilla %d, %d lecturas: de [%d,%d] a [%d,%d]", semilla, len(llegaron),
					antes.FueraMin, antes.FueraMax, ahora.FueraMin, ahora.FueraMax)
			}
			if verdad.FueraMin < ahora.FueraMin || verdad.FueraMax > ahora.FueraMax {
				t.Fatalf("semilla %d: la verdad [%d,%d] quedó fuera de [%d,%d]", semilla,
					verdad.FueraMin, verdad.FueraMax, ahora.FueraMin, ahora.FueraMax)
			}
			antes = ahora
		}
	}
}

// Los tramos cubren todo el periodo, sin huecos ni encimarse.
func FuzzEvaluar(f *testing.F) {
	f.Add(int64(0), int64(3600), []byte("0123456789"))
	f.Fuzz(func(t *testing.T, desde, hasta int64, datos []byte) {
		desde, hasta = desde%1e9, hasta%1e9
		var ls []Lectura
		for i := 0; i+2 < len(datos); i += 3 {
			ls = append(ls, Lectura{desde + int64(datos[i])*97 - 300, float64(int8(datos[i+1])), float64(int8(datos[i+2]))})
		}
		r := Evaluar(ls, regla, desde, hasta)
		if hasta <= desde {
			return
		}
		en := desde
		for i, tr := range r.Tramos {
			if tr.Desde != en || tr.Hasta <= tr.Desde || (i > 0 && r.Tramos[i-1].Clase == tr.Clase) {
				t.Fatalf("tramo %d mal puesto: %+v", i, r.Tramos)
			}
			en = tr.Hasta
		}
		if en != hasta || r.FueraMin > r.FueraMax || r.FueraMax > hasta-desde {
			t.Fatalf("%+v", r)
		}
	})
}
