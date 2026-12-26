// Package simulado imita un contenedor refrigerado: el equipo enfría, se deshiela solo
// cada seis horas y, si se apaga, el aire y la carga se calientan poco a poco.
package simulado

import (
	"math"
	"math/rand/v2"
)

const (
	entreDeshielos = 6 * 60 // minutos
	deshielo       = 20
	afuera         = 32.0
)

type Contenedor struct {
	Consigna            float64
	Suministro, Retorno float64
	carga               float64
	minuto              int
	azar                *rand.Rand
}

func Nuevo(consigna float64, semilla uint64) *Contenedor {
	return &Contenedor{Consigna: consigna, Suministro: consigna, Retorno: consigna + 0.8, carga: consigna + 0.3,
		azar: rand.New(rand.NewPCG(semilla, 7))}
}

// Pasar avanza los minutos pedidos con el equipo encendido o apagado.
func (c *Contenedor) Pasar(minutos int, encendido bool) {
	for range minutos {
		c.minuto++
		deshielando := encendido && c.minuto%entreDeshielos >= entreDeshielos-deshielo
		if encendido && !deshielando {
			c.Suministro += (c.Consigna - c.Suministro) * 0.12
			c.Retorno += (c.carga + 0.5 + (c.Suministro-c.Consigna)*0.3 - c.Retorno) * 0.10
			c.carga += (c.Suministro - c.carga + 0.3) * 0.006
		} else {
			// Sin frío, el aire se calienta rápido y la carga muy despacio.
			tibio := c.carga + (afuera-c.carga)*0.33
			c.Suministro += (tibio - c.Suministro) * 0.022
			c.Retorno += (tibio + 0.6 - c.Retorno) * 0.022
			c.carga += (afuera - c.carga) * 0.0005
		}
	}
}

// Medir da lo que leen los sensores, con su ruido, a décimas de grado.
func (c *Contenedor) Medir() (suministro, retorno float32) {
	leer := func(v float64) float32 { return float32(math.Round((v+c.azar.NormFloat64()*0.08)*10) / 10) }
	return leer(c.Suministro), leer(c.Retorno)
}
