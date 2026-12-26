// Package mensaje define lo que viaja por MQTT entre la caja y el receptor.
//
//	escarcha/v1/<caja>/lecturas   la caja manda lecturas numeradas
//	escarcha/v1/<caja>/guardado   el receptor dice hasta cuál ya guardó (queda retenido)
//	escarcha/v1/<caja>/conexion   «si» o «no»; el «no» lo publica el servidor MQTT si la caja se cae
package mensaje

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
)

const (
	raiz        = "escarcha/v1/"
	MaxLecturas = 500
	MaxBytes    = 64 << 10
)

var (
	idCaja  = regexp.MustCompile(`^[A-Za-z0-9-]{1,32}$`)
	idSerie = regexp.MustCompile(`^[0-9a-f]{16}$`)
)

func CajaValida(id string) bool { return idCaja.MatchString(id) }

func Tema(caja, cual string) string { return raiz + caja + "/" + cual }

// Partir saca la caja y el tipo de un tema.
func Partir(tema string) (caja, cual string, ok bool) {
	resto, ok := strings.CutPrefix(tema, raiz)
	if !ok {
		return "", "", false
	}
	caja, cual, ok = strings.Cut(resto, "/")
	return caja, cual, ok && CajaValida(caja)
}

// Lectura viaja como [hora, suministro, retorno]. Un valor que el sensor no dio viaja como null,
// y una lectura cuyo registro se dañó en la caja viaja con hora 0.
type Lectura struct {
	Hora                int64
	Suministro, Retorno *float32
}

func (l Lectura) MarshalJSON() ([]byte, error) {
	return json.Marshal([3]any{l.Hora, l.Suministro, l.Retorno})
}

func (l *Lectura) UnmarshalJSON(b []byte) error {
	var partes []json.RawMessage
	if err := json.Unmarshal(b, &partes); err != nil {
		return err
	}
	if len(partes) != 3 {
		return errors.New("cada lectura lleva hora, suministro y retorno")
	}
	return errors.Join(json.Unmarshal(partes[0], &l.Hora), json.Unmarshal(partes[1], &l.Suministro), json.Unmarshal(partes[2], &l.Retorno))
}

// Valor convierte una medida en apuntador; lo que no puede ser una temperatura real cuenta como sensor mudo.
func Valor(v float32) *float32 {
	if f := float64(v); math.IsNaN(f) || f < -80 || f > 90 {
		return nil
	}
	return &v
}

// Lote son lecturas seguidas: la primera es el número Primera, la siguiente Primera+1...
type Lote struct {
	Serie    string    `json:"serie"`
	Primera  uint64    `json:"primera"`
	Enviado  int64     `json:"enviado"` // hora de la caja al mandarlo, para saber si su reloj anda mal
	Lecturas []Lectura `json:"lecturas"`
}

func (l Lote) Ultima() uint64 { return l.Primera + uint64(len(l.Lecturas)) - 1 }

func LeerLote(b []byte) (Lote, error) {
	var l Lote
	if len(b) > MaxBytes {
		return l, errors.New("el mensaje es demasiado grande")
	}
	if err := json.Unmarshal(b, &l); err != nil {
		return l, err
	}
	if !idSerie.MatchString(l.Serie) || l.Primera == 0 || l.Primera > math.MaxInt64-MaxLecturas ||
		len(l.Lecturas) == 0 || len(l.Lecturas) > MaxLecturas {
		return l, errors.New("serie, número o cantidad de lecturas fuera de lugar")
	}
	for i, x := range l.Lecturas {
		if x.Hora < 0 || x.Hora > 1<<33 {
			return l, fmt.Errorf("la lectura %d tiene una hora imposible", i)
		}
		for _, v := range []*float32{x.Suministro, x.Retorno} {
			if v != nil && Valor(*v) == nil {
				return l, fmt.Errorf("la lectura %d tiene una temperatura imposible", i)
			}
		}
	}
	return l, nil
}

// Guardado confirma que todo hasta Hasta ya está en la base.
type Guardado struct {
	Serie string `json:"serie"`
	Hasta uint64 `json:"hasta"`
}
