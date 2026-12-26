package diario

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func abrir(t *testing.T, dir string) *Diario {
	t.Helper()
	d, err := Abrir(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Cerrar() })
	return d
}

func anotar(t *testing.T, d *Diario, n int) {
	t.Helper()
	for range n {
		h := int64(d.Ultima()+1) * 300
		if _, err := d.Anotar(h, float32(h), 5); err != nil {
			t.Fatal(err)
		}
	}
}

func revisar(t *testing.T, d *Diario, desde, hasta uint64) {
	t.Helper()
	es, err := d.Desde(desde, 1<<20)
	if err != nil || len(es) != int(hasta-desde+1) {
		t.Fatalf("quería de %d a %d, hay %d (%v)", desde, hasta, len(es), err)
	}
	for i, e := range es {
		if e.Num != desde+uint64(i) || e.Hora != int64(e.Num)*300 || e.Suministro != float32(e.Hora) {
			t.Fatalf("lectura %d mal: %+v", desde+uint64(i), e)
		}
	}
}

func TestSigueDondeIba(t *testing.T) {
	dir := t.TempDir()
	d := abrir(t, dir)
	serie := d.Serie()
	anotar(t, d, 10)
	if err := d.Confirmar(4); err != nil {
		t.Fatal(err)
	}
	d.Cerrar()
	d = abrir(t, dir)
	if d.Serie() != serie || d.Ultima() != 10 || d.Confirmada() != 4 {
		t.Fatalf("serie %s, última %d, confirmada %d", d.Serie(), d.Ultima(), d.Confirmada())
	}
	revisar(t, d, 5, 10)
	d.Confirmar(3)  // una confirmación vieja no regresa
	d.Confirmar(99) // ni se confirma lo que no existe
	if d.Confirmada() != 4 {
		t.Fatal(d.Confirmada())
	}
}

// Corta el archivo en cada byte posible del final, como si se fuera la luz al escribir.
func TestSeVaLaLuzAlEscribir(t *testing.T) {
	origen := t.TempDir()
	d := abrir(t, origen)
	anotar(t, d, 3)
	d.Cerrar()
	todo, err := os.ReadFile(filepath.Join(origen, "lecturas"))
	if err != nil {
		t.Fatal(err)
	}
	for corte := cabeza; corte <= len(todo); corte++ {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "lecturas"), todo[:corte], 0o600)
		d := abrir(t, dir)
		if quiero := uint64((corte - cabeza) / registro); d.Ultima() != quiero {
			t.Fatalf("corte en %d: última %d, quería %d", corte, d.Ultima(), quiero)
		}
		anotar(t, d, 2)
		revisar(t, d, 1, d.Ultima())
		d.Cerrar()
	}
	// El sistema puede reservar el espacio y dejarlo en ceros.
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "lecturas"), append(append([]byte{}, todo...), make([]byte, 47)...), 0o600)
	if d := abrir(t, dir); d.Ultima() != 3 {
		t.Fatal(d.Ultima())
	}
}

func TestUnRegistroDanadoNoArrastraALosDemas(t *testing.T) {
	dir := t.TempDir()
	d := abrir(t, dir)
	anotar(t, d, 5)
	d.Cerrar()
	ruta := filepath.Join(dir, "lecturas")
	b, _ := os.ReadFile(ruta)
	b[cabeza+2*registro+9] ^= 1
	os.WriteFile(ruta, b, 0o600)
	d = abrir(t, dir)
	es, err := d.Desde(1, 10)
	if err != nil || len(es) != 5 {
		t.Fatal(len(es), err)
	}
	if es[2].Hora != 0 || !math.IsNaN(float64(es[2].Retorno)) || es[3].Hora != 1200 {
		t.Fatalf("%+v", es)
	}
}

func TestLiberaElEspacioConfirmado(t *testing.T) {
	dir := t.TempDir()
	d := abrir(t, dir)
	// Sin pasar por Anotar, que espera al disco en cada una.
	for n := uint64(1); n <= compactar+100; n++ {
		d.f.WriteAt(codificar(Entrada{n, int64(n) * 300, float32(n * 300), 5}), d.lugar(n))
		d.ultima = n
	}
	if err := d.Confirmar(compactar + 40); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(filepath.Join(dir, "lecturas"))
	if info.Size() != cabeza+60*registro {
		t.Fatalf("quedó de %d bytes", info.Size())
	}
	anotar(t, d, 1)
	d.Cerrar()
	d = abrir(t, dir)
	if d.Confirmada() != compactar+40 {
		t.Fatal(d.Confirmada())
	}
	revisar(t, d, compactar+41, compactar+101)
}

func TestNoAbreUnArchivoAjeno(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "lecturas"), []byte("hola"), 0o600)
	if _, err := Abrir(dir); err == nil {
		t.Fatal("debió fallar")
	}
}
