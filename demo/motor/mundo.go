// El motor de la página: un viaje de un día visto desde el contenedor y desde la oficina.
// El juicio y los avisos son los mismos paquetes que usa el receptor; el envío aquí es simulado.
package main

import (
	"math"
	"time"

	"github.com/ChristianIvanDev/escarcha/aviso"
	"github.com/ChristianIvanDev/escarcha/juicio"
	"github.com/ChristianIvanDev/escarcha/simulado"
)

var regla = juicio.Regla{Minima: 2, Maxima: 8, Tolerancia: 30 * 60, Cada: 5 * 60}

const (
	pasos    = 24 * 12
	porPaso  = 7 // cuántas lecturas atrasadas alcanzan a salir en cada paso
	consigna = 5
)

// inicio es medianoche: el disco empieza arriba.
var inicio = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Unix()

type punto [3]float64 // paso, suministro, retorno

type noticia struct {
	Supo   int64         `json:"supo"`
	Paso   int64         `json:"paso"`
	Estado juicio.Estado `json:"estado"`
	Texto  string        `json:"texto"`
}

type foto struct {
	Hora     int64            `json:"hora"` // segundos desde que empezó
	Real     punto            `json:"real"`
	Llegaron []punto          `json:"llegaron"`
	Guardado int              `json:"guardado"` // lecturas que esperan en la caja
	Verdad   juicio.Resultado `json:"verdad"`
	Oficina  juicio.Resultado `json:"oficina"`
	Ultima   bool             `json:"ultima"` // si el último dato recibido estaba en rango
	Aviso    *noticia         `json:"aviso"`
	Fin      bool             `json:"fin"`
}

type mundo struct {
	cont     *simulado.Contenedor
	paso     int
	reales   []juicio.Lectura
	llegadas []juicio.Lectura
	enviadas int
	antes    juicio.Resultado
}

func nuevo(semilla uint64) *mundo { return &mundo{cont: simulado.Nuevo(consigna, semilla)} }

func (m *mundo) avanzar(frio, senal bool) foto {
	if m.paso >= pasos {
		return foto{Fin: true, Hora: pasos * regla.Cada, Llegaron: []punto{}, Verdad: juicio.Evaluar(m.reales, regla, inicio, inicio+pasos*regla.Cada), Oficina: m.antes}
	}
	m.cont.Pasar(int(regla.Cada/60), frio)
	s, r := m.cont.Medir()
	m.reales = append(m.reales, juicio.Lectura{Hora: inicio + int64(m.paso)*regla.Cada, Suministro: float64(s), Retorno: float64(r)})
	m.paso++
	hasta := inicio + int64(m.paso)*regla.Cada
	f := foto{Hora: hasta - inicio, Real: m.punto(m.paso - 1), Llegaron: []punto{}, Fin: m.paso == pasos}
	if senal {
		for n := 0; n < porPaso && m.enviadas < len(m.reales); n++ {
			f.Llegaron = append(f.Llegaron, m.punto(m.enviadas))
			m.llegadas = append(m.llegadas, m.reales[m.enviadas])
			m.enviadas++
		}
	}
	f.Guardado = len(m.reales) - m.enviadas
	f.Verdad = juicio.Evaluar(m.reales, regla, inicio, hasta)
	f.Oficina = juicio.Evaluar(m.llegadas, regla, inicio, hasta)
	f.Ultima = m.enviadas == 0 || enRango(m.reales[m.enviadas-1])
	if a := aviso.Comparar(m.antes, f.Oficina, regla, time.UTC); a != nil {
		f.Aviso = &noticia{hasta - inicio, a.Desde - inicio, a.Estado, a.Texto}
	}
	m.antes = f.Oficina
	return f
}

func (m *mundo) punto(i int) punto {
	redondo := func(v float64) float64 { return math.Round(v*10) / 10 }
	return punto{float64(i), redondo(m.reales[i].Suministro), redondo(m.reales[i].Retorno)}
}

func enRango(l juicio.Lectura) bool { return l.Retorno <= regla.Maxima && l.Suministro >= regla.Minima }
