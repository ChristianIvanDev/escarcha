package mensaje

import (
	"encoding/json"
	"math"
	"testing"
)

func TestIdaYVuelta(t *testing.T) {
	lote := Lote{"00112233445566ff", 7, 1000, []Lectura{{900, Valor(4.5), nil}, {Hora: 0}}}
	b, err := json.Marshal(lote)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"serie":"00112233445566ff","primera":7,"enviado":1000,"lecturas":[[900,4.5,null],[0,null,null]]}` {
		t.Fatal(string(b))
	}
	l, err := LeerLote(b)
	if err != nil || l.Ultima() != 8 || *l.Lecturas[0].Suministro != 4.5 || l.Lecturas[0].Retorno != nil {
		t.Fatal(l, err)
	}
}

func TestRechaza(t *testing.T) {
	const s = `{"serie":"00112233445566ff",`
	for _, malo := range []string{``, `null`, `{}`, s + `"primera":0,"lecturas":[[1,1,1]]}`, s + `"primera":1,"lecturas":[]}`,
		s + `"primera":1,"lecturas":[[1,1]]}`, s + `"primera":1,"lecturas":[[-1,1,1]]}`, s + `"primera":1,"lecturas":[[1,500,1]]}`,
		s + `"primera":18446744073709551615,"lecturas":[[1,1,1]]}`, `{"serie":"x","primera":1,"lecturas":[[1,1,1]]}`} {
		if _, err := LeerLote([]byte(malo)); err == nil {
			t.Errorf("aceptó %s", malo)
		}
	}
	if Valor(float32(math.Inf(1))) != nil || Valor(float32(math.NaN())) != nil {
		t.Error("aceptó una temperatura imposible")
	}
	for _, tema := range []string{"escarcha/v1/a", "otra/v1/a/lecturas", "escarcha/v1//lecturas", "escarcha/v1/a b/lecturas"} {
		if _, _, ok := Partir(tema); ok {
			t.Errorf("aceptó el tema %s", tema)
		}
	}
}

func FuzzLeerLote(f *testing.F) {
	f.Add([]byte(`{"serie":"00112233445566ff","primera":7,"lecturas":[[900,4.5,null]]}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		l, err := LeerLote(b)
		if err != nil {
			return
		}
		otra, err := json.Marshal(l)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := LeerLote(otra); err != nil && len(otra) <= MaxBytes {
			t.Fatalf("%s: %v", otra, err)
		}
	})
}
