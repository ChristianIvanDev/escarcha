// Package aviso decide cuándo vale la pena molestar a alguien, y con qué palabras.
package aviso

import (
	"fmt"
	"time"

	"github.com/ChristianIvanDev/escarcha/juicio"
)

type Aviso struct {
	Estado juicio.Estado `json:"estado"`
	Texto  string        `json:"texto"`
	Desde  int64         `json:"desde"` // cuándo pasó, que puede ser mucho antes de cuando se supo
}

// Comparar devuelve un aviso si lo que se sabe ahora cambia algo, o nil si no hay nada nuevo que decir.
func Comparar(antes, ahora juicio.Resultado, r juicio.Regla, zona *time.Location) *Aviso {
	hora := func(s int64) string { return time.Unix(s, 0).In(zona).Format("15:04 del 02/01") }
	huecoAntes, huecoAhora := hueco(antes, r), hueco(ahora, r)
	switch {
	case len(ahora.Excursiones) > len(antes.Excursiones):
		e := nueva(antes, ahora)
		como := "arriba de la máxima"
		if e.Clase == juicio.Frio {
			como = "abajo de la mínima"
		}
		return &Aviso{juicio.Riesgo, fmt.Sprintf("La carga estuvo %s desde las %s. Van %s seguros fuera de rango%s.",
			como, hora(e.Desde), Duracion(ahora.FueraMin), quiza(ahora)), e.Desde}
	case ahora.Estado == juicio.Duda && antes.Estado != juicio.Duda:
		desde := ahora.Tramos[0].Desde
		if huecoAhora != nil {
			desde = huecoAhora.Desde
		}
		return &Aviso{juicio.Duda, fmt.Sprintf("No hay lecturas desde las %s. No se sabe si la carga sigue en rango.", hora(desde)), desde}
	case ahora.Estado == juicio.Riesgo && huecoAhora != nil && huecoAntes == nil:
		return &Aviso{juicio.Riesgo, fmt.Sprintf("Otra vez no hay lecturas, desde las %s. Van %s seguros fuera de rango%s.",
			hora(huecoAhora.Desde), Duracion(ahora.FueraMin), quiza(ahora)), huecoAhora.Desde}
	case ahora.Estado == juicio.EnRango && antes.Estado == juicio.Duda:
		return &Aviso{juicio.EnRango, "Llegaron las lecturas que faltaban: la carga siguió en rango.", antes.Tramos[0].Desde}
	case ahora.Estado == juicio.Riesgo && antes.Estado == juicio.Riesgo && huecoAhora == nil && huecoAntes != nil:
		return &Aviso{juicio.Riesgo, fmt.Sprintf("Llegaron las lecturas que faltaban: estuvo %s fuera de rango.", Duracion(ahora.FueraMin)), ahora.Excursiones[0].Desde}
	case huecoAntes == nil && recuperada(ahora, r) && !recuperada(antes, r):
		t := ahora.Tramos[ultimo(ahora, len(ahora.Tramos), r)]
		return &Aviso{ahora.Estado, fmt.Sprintf("Volvió a estar en rango a las %s. Estuvo %s fuera.", hora(t.Desde), Duracion(ahora.FueraMin)), t.Desde}
	}
	return nil
}

// recuperada dice si la carga acaba de pasar de una excursión a llevar un buen rato en rango.
func recuperada(r juicio.Resultado, regla juicio.Regla) bool {
	i := ultimo(r, len(r.Tramos), regla)
	if i < 1 || r.Tramos[i].Clase != juicio.Bien || r.Tramos[i].Hasta-r.Tramos[i].Desde < regla.Tolerancia {
		return false
	}
	j := ultimo(r, i, regla)
	return j >= 0 && (r.Tramos[j].Clase == juicio.Calor || r.Tramos[j].Clase == juicio.Frio) && r.Tramos[j].Hasta-r.Tramos[j].Desde >= regla.Tolerancia
}

// ultimo es el tramo anterior a i, sin contar los huecos cortos: el dato más nuevo siempre viene un poco atrás.
func ultimo(r juicio.Resultado, i int, regla juicio.Regla) int {
	for i--; i >= 0; i-- {
		if t := r.Tramos[i]; t.Clase != juicio.SinDatos || t.Hasta-t.Desde >= regla.Tolerancia {
			break
		}
	}
	return i
}

func quiza(r juicio.Resultado) string {
	if r.FueraMax-r.FueraMin < 60 {
		return ""
	}
	return ", y pudieron ser " + Duracion(r.FueraMax)
}

// nueva es la primera excursión que antes no se conocía.
func nueva(antes, ahora juicio.Resultado) juicio.Tramo {
	for _, e := range ahora.Excursiones {
		vista := false
		for _, a := range antes.Excursiones {
			vista = vista || (a.Clase == e.Clase && a.Desde < e.Hasta && e.Desde < a.Hasta)
		}
		if !vista {
			return e
		}
	}
	return ahora.Excursiones[len(ahora.Excursiones)-1]
}

// hueco es el último tramo sin datos que por sí solo podría esconder una excursión.
func hueco(r juicio.Resultado, regla juicio.Regla) *juicio.Tramo {
	for i := len(r.Tramos) - 1; i >= 0; i-- {
		if t := r.Tramos[i]; t.Clase == juicio.SinDatos && t.Hasta-t.Desde >= regla.Tolerancia {
			return &t
		}
	}
	return nil
}

// Duracion escribe segundos como «3 h 20 min».
func Duracion(s int64) string {
	m := s / 60
	switch {
	case m < 60:
		return fmt.Sprintf("%d min", m)
	case m%60 == 0:
		return fmt.Sprintf("%d h", m/60)
	}
	return fmt.Sprintf("%d h %d min", m/60, m%60)
}
