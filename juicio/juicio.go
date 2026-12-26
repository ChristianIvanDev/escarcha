// Package juicio decide si una carga refrigerada estuvo en riesgo cuando faltan lecturas.
//
// No usa la hora del sistema ni guarda nada: con las mismas lecturas, en cualquier orden y aunque
// vengan repetidas, da siempre el mismo resultado.
package juicio

import (
	"cmp"
	"math"
	"slices"
)

// Lectura es lo que midió la caja en un momento. Un valor NaN significa que el sensor no contestó.
type Lectura struct {
	Hora       int64   // segundos desde 1970
	Suministro float64 // aire que sale del equipo hacia la carga: el punto más frío
	Retorno    float64 // aire que vuelve de la carga: el punto más caliente
}

// Regla son los límites que pide la carga. Los tiempos van en segundos.
type Regla struct {
	Minima, Maxima float64
	Tolerancia     int64 // cuánto puede estar fuera de rango sin que importe
	Cada           int64 // cada cuánto mide la caja
}

type Clase string

const (
	Bien     Clase = "bien"
	Calor    Clase = "calor"
	Frio     Clase = "frio"
	SinDatos Clase = "sin_datos"
)

type Estado string

const (
	EnRango Estado = "bien"
	Duda    Estado = "duda"   // con lo que falta por saber, pudo estar en riesgo
	Riesgo  Estado = "riesgo" // pasó más tiempo fuera de rango del que tolera
)

type Tramo struct {
	Clase Clase `json:"clase"`
	Desde int64 `json:"desde"`
	Hasta int64 `json:"hasta"`
}

func (t Tramo) dura() int64 { return t.Hasta - t.Desde }

// Resultado dice qué pasó y, sobre todo, cuánto no se sabe.
type Resultado struct {
	Estado Estado `json:"estado"`
	// La carga estuvo fuera de rango entre FueraMin y FueraMax segundos, sin contar los picos tolerados.
	FueraMin int64 `json:"fuera_min"`
	FueraMax int64 `json:"fuera_max"`
	// Excursiones son los tramos seguros que rebasan la tolerancia.
	Excursiones []Tramo `json:"excursiones"`
	SinDatos    int64   `json:"sin_datos"`
	Tramos      []Tramo `json:"tramos"`
}

// Evaluar revisa el periodo [desde, hasta). Las lecturas de fuera del periodo no cuentan.
func Evaluar(lecturas []Lectura, r Regla, desde, hasta int64) Resultado {
	res := Resultado{Estado: EnRango, Excursiones: []Tramo{}, Tramos: []Tramo{}}
	if hasta <= desde || r.Cada <= 0 {
		return res
	}
	res.Tramos = tramos(ordenar(lecturas, desde, hasta), r, desde, hasta)

	contado := make([]bool, len(res.Tramos))
	for _, clase := range []Clase{Calor, Frio} {
		for i := 0; i < len(res.Tramos); {
			// Una racha junta los tramos de esta clase con los huecos que los tocan.
			j, dura := i, int64(0)
			for j < len(res.Tramos) && (res.Tramos[j].Clase == clase || res.Tramos[j].Clase == SinDatos) {
				dura += res.Tramos[j].dura()
				j++
			}
			for k := i; k < j; k++ {
				t := res.Tramos[k]
				if t.Clase == clase && t.dura() >= r.Tolerancia {
					res.FueraMin += t.dura()
					res.Excursiones = append(res.Excursiones, t)
				}
				if dura >= r.Tolerancia && !contado[k] {
					contado[k] = true
					res.FueraMax += t.dura()
				}
			}
			i = j + 1
		}
	}
	slices.SortFunc(res.Excursiones, func(a, b Tramo) int { return cmp.Compare(a.Desde, b.Desde) })
	for _, t := range res.Tramos {
		if t.Clase == SinDatos {
			res.SinDatos += t.dura()
		}
	}
	switch {
	case len(res.Excursiones) > 0:
		res.Estado = Riesgo
	case res.FueraMax > 0:
		res.Estado = Duda
	}
	return res
}

// ordenar deja una lectura por hora. Si dos no coinciden se queda con lo peor de ambas,
// para que el resultado no dependa de cuál llegó primero.
func ordenar(lecturas []Lectura, desde, hasta int64) []Lectura {
	ls := make([]Lectura, 0, len(lecturas))
	for _, l := range lecturas {
		if l.Hora >= desde && l.Hora < hasta {
			ls = append(ls, l)
		}
	}
	slices.SortFunc(ls, func(a, b Lectura) int { return cmp.Compare(a.Hora, b.Hora) })
	n := 0
	for _, l := range ls {
		if n > 0 && ls[n-1].Hora == l.Hora {
			ls[n-1].Suministro = peor(ls[n-1].Suministro, l.Suministro, math.Min)
			ls[n-1].Retorno = peor(ls[n-1].Retorno, l.Retorno, math.Max)
			continue
		}
		ls[n] = l
		n++
	}
	return ls[:n]
}

func peor(a, b float64, elegir func(x, y float64) float64) float64 {
	switch {
	case math.IsNaN(a):
		return b
	case math.IsNaN(b):
		return a
	}
	return elegir(a, b)
}

func tramos(ls []Lectura, r Regla, desde, hasta int64) []Tramo {
	var out []Tramo
	poner := func(c Clase, a, b int64) {
		a, b = max(a, desde), min(b, hasta)
		if b <= a {
			return
		}
		if n := len(out); n > 0 && out[n-1].Clase == c {
			out[n-1].Hasta = b
			return
		}
		out = append(out, Tramo{c, a, b})
	}
	if len(ls) == 0 {
		poner(SinDatos, desde, hasta)
		return out
	}
	poner(SinDatos, desde, ls[0].Hora)
	for i, l := range ls {
		// Una lectura vale hasta la siguiente, si no se tardó más de vez y media lo normal.
		vale, sigue := l.Hora+r.Cada, hasta
		if i+1 < len(ls) {
			sigue = ls[i+1].Hora
			if sigue-l.Hora <= r.Cada+r.Cada/2 {
				vale = sigue
			}
		}
		vale = min(vale, sigue)
		poner(clasificar(l, r), l.Hora, vale)
		poner(SinDatos, vale, sigue)
	}
	return out
}

// clasificar compara el lado caliente con la máxima y el lado frío con la mínima.
func clasificar(l Lectura, r Regla) Clase {
	switch {
	case l.Retorno > r.Maxima:
		return Calor
	case l.Suministro < r.Minima:
		return Frio
	case math.IsNaN(l.Retorno) || math.IsNaN(l.Suministro):
		return SinDatos
	}
	return Bien
}
