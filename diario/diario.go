// Package diario guarda en disco las lecturas que todavía no confirma el receptor.
//
// Es un archivo de registros del mismo tamaño: la posición dice el número de la lectura y cada
// registro lleva su suma de comprobación. Si se va la luz a media escritura, al abrir se quita
// lo que quedó a medias y se sigue desde ahí.
package diario

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

const (
	marca     = "ESCARCH1"
	cabeza    = 32 // marca, serie, primera lectura y suma
	registro  = 20 // hora, suministro, retorno y suma
	compactar = 4096
)

// Entrada es una lectura numerada. Si su registro se dañó, Hora es 0.
type Entrada struct {
	Num                 uint64
	Hora                int64
	Suministro, Retorno float32
}

type Diario struct {
	mu         sync.Mutex
	dir        string
	f          *os.File
	serie      [8]byte
	base       uint64 // número de la primera lectura del archivo
	ultima     uint64
	confirmada uint64
}

// Abrir abre el diario de una carpeta, o lo empieza. Solo un proceso puede usarlo a la vez.
func Abrir(dir string) (*Diario, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	d := &Diario{dir: dir}
	ruta := filepath.Join(dir, "lecturas")
	f, err := os.OpenFile(ruta, os.O_RDWR, 0)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if _, err := rand.Read(d.serie[:]); err != nil {
			return nil, err
		}
		d.base = 1
		if f, err = d.escribirArchivo(nil); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	}
	d.f = f
	if err := d.recuperar(); err != nil {
		f.Close()
		return nil, err
	}
	return d, nil
}

func (d *Diario) recuperar() error {
	var c [cabeza]byte
	if _, err := d.f.ReadAt(c[:], 0); err != nil || string(c[:8]) != marca ||
		crc32.ChecksumIEEE(c[:24]) != binary.LittleEndian.Uint32(c[24:]) {
		return fmt.Errorf("%s no es un diario de Escarcha o se dañó su inicio", d.f.Name())
	}
	copy(d.serie[:], c[8:16])
	d.base = binary.LittleEndian.Uint64(c[16:])
	info, err := d.f.Stat()
	if err != nil {
		return err
	}
	d.ultima = d.base - 1 + uint64(info.Size()-cabeza)/registro
	for d.ultima >= d.base {
		e, err := d.leer(d.ultima)
		if err != nil {
			return err
		}
		if e.Hora != 0 {
			break
		}
		d.ultima--
	}
	if err := d.f.Truncate(d.lugar(d.ultima + 1)); err != nil {
		return err
	}
	// La confirmación es solo un ahorro: si falta o es rara, se vuelve a mandar y ya.
	d.confirmada = d.base - 1
	if b, err := os.ReadFile(filepath.Join(d.dir, "confirmada")); err == nil {
		if n, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64); err == nil && n >= d.confirmada && n <= d.ultima {
			d.confirmada = n
		}
	}
	return nil
}

func (d *Diario) lugar(num uint64) int64 { return cabeza + int64(num-d.base)*registro }

func suma(num uint64, b []byte) uint32 {
	return crc32.Update(crc32.ChecksumIEEE(binary.LittleEndian.AppendUint64(nil, num)), crc32.IEEETable, b)
}

func codificar(e Entrada) []byte {
	b := make([]byte, 0, registro)
	b = binary.LittleEndian.AppendUint64(b, uint64(e.Hora))
	b = binary.LittleEndian.AppendUint32(b, math.Float32bits(e.Suministro))
	b = binary.LittleEndian.AppendUint32(b, math.Float32bits(e.Retorno))
	return binary.LittleEndian.AppendUint32(b, suma(e.Num, b))
}

func decodificar(num uint64, b []byte) Entrada {
	nan := float32(math.NaN())
	if suma(num, b[:16]) != binary.LittleEndian.Uint32(b[16:]) {
		return Entrada{Num: num, Suministro: nan, Retorno: nan}
	}
	return Entrada{num, int64(binary.LittleEndian.Uint64(b)),
		math.Float32frombits(binary.LittleEndian.Uint32(b[8:])), math.Float32frombits(binary.LittleEndian.Uint32(b[12:]))}
}

func (d *Diario) leer(num uint64) (Entrada, error) {
	var b [registro]byte
	if _, err := d.f.ReadAt(b[:], d.lugar(num)); err != nil {
		return Entrada{}, err
	}
	return decodificar(num, b[:]), nil
}

// Anotar guarda una lectura y espera a que esté en el disco.
func (d *Diario) Anotar(hora int64, suministro, retorno float32) (uint64, error) {
	if hora <= 0 {
		return 0, errors.New("la hora de la lectura debe ser mayor que cero")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	num := d.ultima + 1
	if _, err := d.f.WriteAt(codificar(Entrada{num, hora, suministro, retorno}), d.lugar(num)); err != nil {
		return 0, err
	}
	if err := d.f.Sync(); err != nil {
		return 0, err
	}
	d.ultima = num
	return num, nil
}

// Desde devuelve hasta n lecturas seguidas a partir de num.
func (d *Diario) Desde(num uint64, n int) ([]Entrada, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	num = max(num, d.base)
	if num > d.ultima {
		return nil, nil
	}
	b := make([]byte, min(uint64(n), d.ultima-num+1)*registro)
	if _, err := d.f.ReadAt(b, d.lugar(num)); err != nil && err != io.EOF {
		return nil, err
	}
	es := make([]Entrada, len(b)/registro)
	for i := range es {
		es[i] = decodificar(num+uint64(i), b[i*registro:(i+1)*registro])
	}
	return es, nil
}

// Confirmar anota que el receptor ya guardó todo hasta num, y de vez en cuando libera ese espacio.
func (d *Diario) Confirmar(num uint64) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if num <= d.confirmada || num > d.ultima {
		return nil
	}
	if err := reemplazar(filepath.Join(d.dir, "confirmada"), []byte(strconv.FormatUint(num, 10))); err != nil {
		return err
	}
	d.confirmada = num
	if num-d.base+1 < compactar {
		return nil
	}
	resto := make([]byte, d.lugar(d.ultima+1)-d.lugar(num+1))
	if _, err := d.f.ReadAt(resto, d.lugar(num+1)); err != nil && err != io.EOF {
		return err
	}
	vieja := d.base
	d.base = num + 1
	f, err := d.escribirArchivo(resto)
	if err != nil {
		d.base = vieja
		return err
	}
	d.f = f
	return nil
}

// escribirArchivo pone un archivo nuevo en lugar del actual, de un solo golpe.
func (d *Diario) escribirArchivo(cuerpo []byte) (*os.File, error) {
	b := append(make([]byte, 0, cabeza+len(cuerpo)), marca...)
	b = append(b, d.serie[:]...)
	b = binary.LittleEndian.AppendUint64(b, d.base)
	b = binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(b))
	b = append(append(b, 0, 0, 0, 0), cuerpo...)
	ruta := filepath.Join(d.dir, "lecturas")
	if err := escribirAparte(ruta, b); err != nil {
		return nil, err
	}
	if d.f != nil { // Windows no deja reemplazar un archivo abierto
		d.f.Close()
	}
	errCambio := cambiar(ruta)
	f, err := os.OpenFile(ruta, os.O_RDWR, 0)
	if errCambio != nil && f != nil {
		d.f = f // sigue el de antes
		return nil, errCambio
	}
	return f, errors.Join(errCambio, err)
}

func reemplazar(ruta string, b []byte) error {
	if err := escribirAparte(ruta, b); err != nil {
		return err
	}
	return cambiar(ruta)
}

func escribirAparte(ruta string, b []byte) error {
	f, err := os.OpenFile(ruta+".nuevo", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	return errors.Join(err, f.Sync(), f.Close())
}

func cambiar(ruta string) error {
	if err := os.Rename(ruta+".nuevo", ruta); err != nil {
		return err
	}
	// En Linux el cambio de nombre también se asegura en la carpeta. Windows no deja abrirla y no hace falta.
	if dir, err := os.Open(filepath.Dir(ruta)); err == nil {
		_ = dir.Sync()
		dir.Close()
	}
	return nil
}

// Serie identifica a este diario: si se cambia la memoria de la caja, los números empiezan de nuevo con otra serie.
func (d *Diario) Serie() string { return hex.EncodeToString(d.serie[:]) }

func (d *Diario) Ultima() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.ultima
}

func (d *Diario) Confirmada() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.confirmada
}

func (d *Diario) Cerrar() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.f.Close()
}
