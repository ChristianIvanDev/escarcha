package main

import (
	"testing"

	"github.com/ChristianIvanDev/escarcha/juicio"
)

func viaje(t *testing.T, semilla uint64, frio, senal func(hora float64) bool, ver func(f foto)) foto {
	t.Helper()
	m := nuevo(semilla)
	for i := 0; ; i++ {
		h := float64(i) / 12
		f := m.avanzar(frio(h), senal(h))
		if ver != nil {
			ver(f)
		}
		if f.Fin {
			return f
		}
	}
}

func siempre(float64) bool { return true }
func menos(a, b float64) func(float64) bool {
	return func(h float64) bool { return h < a || h >= b }
}

func TestUnViajeNormalNoMolesta(t *testing.T) {
	for s := range uint64(20) {
		pico := 0
		f := viaje(t, s, siempre, siempre, func(f foto) {
			if f.Aviso != nil {
				t.Fatalf("semilla %d: %+v", s, f.Aviso)
			}
			if f.Real[2] > regla.Maxima {
				pico++
			}
		})
		if f.Oficina.Estado != juicio.EnRango || pico == 0 {
			t.Fatalf("semilla %d: %s, con %d lecturas de deshielo fuera de rango", s, f.Oficina.Estado, pico)
		}
	}
}

func TestLaOficinaNuncaAseguraDeMas(t *testing.T) {
	var estados []juicio.Estado
	f := viaje(t, 1, menos(11.5, 14), menos(9, 17), func(f foto) {
		if f.Oficina.FueraMin > f.Verdad.FueraMin || f.Oficina.FueraMax < f.Verdad.FueraMax {
			t.Fatalf("a las %d s: la oficina dice [%d,%d] y fue %d", f.Hora, f.Oficina.FueraMin, f.Oficina.FueraMax, f.Verdad.FueraMin)
		}
		if f.Aviso != nil {
			estados = append(estados, f.Aviso.Estado)
			t.Log(f.Aviso.Supo/60, f.Aviso.Texto)
		}
	})
	if f.Oficina.Estado != juicio.Riesgo || f.Oficina.FueraMin != f.Verdad.FueraMin || f.Guardado != 0 {
		t.Fatalf("%+v", f)
	}
	if len(estados) < 3 || estados[0] != juicio.Duda || estados[1] != juicio.Riesgo {
		t.Fatal(estados)
	}
}
