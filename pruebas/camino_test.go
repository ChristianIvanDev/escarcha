// Package pruebas corre la caja, un servidor MQTT y el receptor juntos, y les tira la señal.
package pruebas

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mqtt "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"

	"github.com/ChristianIvanDev/escarcha/almacen"
	"github.com/ChristianIvanDev/escarcha/caja"
	"github.com/ChristianIvanDev/escarcha/diario"
	"github.com/ChristianIvanDev/escarcha/juicio"
	"github.com/ChristianIvanDev/escarcha/mensaje"
	"github.com/ChristianIvanDev/escarcha/receptor"
)

var regla = juicio.Regla{Minima: 2, Maxima: 8, Tolerancia: 1800, Cada: 300}

func base(t *testing.T) *almacen.Almacen {
	t.Helper()
	dsn := os.Getenv("ESCARCHA_DSN")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("falta ESCARCHA_DSN")
		}
		t.Skip("sin ESCARCHA_DSN no hay base donde probar")
	}
	a, err := almacen.Abrir(t.Context(), dsn, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Cerrar)
	if _, err := a.Pool.Exec(t.Context(), `TRUNCATE avisos, viajes, lecturas, series, cajas`); err != nil {
		t.Fatal(err)
	}
	return a
}

// central es un servidor MQTT que olvida todo al apagarse: el peor caso.
type central struct {
	dir string
	s   *mqtt.Server
}

func (c *central) prender(t *testing.T) {
	c.s = mqtt.New(&mqtt.Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	_ = c.s.AddHook(new(auth.AllowHook), nil)
	for i := 0; ; i++ {
		err := c.s.AddListener(listeners.NewTCP(listeners.Config{ID: "t", Address: c.dir}))
		if err == nil {
			break
		}
		if i > 50 {
			t.Error(err)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	go c.s.Serve()
}

// antena está entre la caja y el servidor. Sin señal corta lo que haya y no deja entrar.
type antena struct {
	l     net.Listener
	hay   atomic.Bool
	mu    sync.Mutex
	conns map[net.Conn]bool
}

func nuevaAntena(t *testing.T, destino string) *antena {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	a := &antena{l: l, conns: map[net.Conn]bool{}}
	t.Cleanup(func() { l.Close(); a.senal(false) })
	a.hay.Store(true)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			d, err := net.Dial("tcp", destino)
			if err != nil || !a.hay.Load() {
				c.Close()
				if d != nil {
					d.Close()
				}
				continue
			}
			a.mu.Lock()
			a.conns[c], a.conns[d] = true, true
			a.mu.Unlock()
			pasar := func(x, y net.Conn) {
				_, _ = io.Copy(x, y)
				x.Close()
				y.Close()
				a.mu.Lock()
				delete(a.conns, x)
				a.mu.Unlock()
			}
			go pasar(c, d)
			go pasar(d, c)
		}
	}()
	return a
}

func (a *antena) senal(hay bool) {
	a.hay.Store(hay)
	if hay {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for c := range a.conns {
		c.Close()
	}
}

func direccion(s string) *url.URL { return &url.URL{Scheme: "mqtt", Host: s} }

func TestNoSePierdeNada(t *testing.T) {
	a := base(t)
	ctx := t.Context()
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	c := &central{dir: l.Addr().String()}
	l.Close()
	c.prender(t)
	defer func() { c.s.Close() }()

	var vuelta sync.WaitGroup
	defer vuelta.Wait()
	prenderReceptor := func() context.CancelFunc {
		rctx, apagar := context.WithCancel(ctx)
		vuelta.Go(func() {
			if err := receptor.Correr(rctx, receptor.Config{Servidor: direccion(c.dir), Almacen: a, Revision: 300 * time.Millisecond}); err != nil {
				t.Error(err)
			}
		})
		return apagar
	}
	apagarReceptor := prenderReceptor()
	defer func() { apagarReceptor() }()

	const lecturas = 1500
	inicio := time.Now().Add(-lecturas * 5 * time.Minute).Truncate(5 * time.Minute)
	type equipo struct {
		id     string
		d      *diario.Diario
		viaje  int64
		verdad []juicio.Lectura
		antena *antena
	}
	var equipos []*equipo
	var midiendo sync.WaitGroup
	for n, id := range []string{"C1", "C2", "C3"} {
		if err := a.AltaCaja(ctx, id); err != nil {
			t.Fatal(err)
		}
		fin := inicio.Add(lecturas * 5 * time.Minute)
		viaje, err := a.NuevoViaje(ctx, almacen.Viaje{Caja: id, Carga: "prueba", Regla: regla, Inicio: inicio, Fin: &fin})
		if err != nil {
			t.Fatal(err)
		}
		d, err := diario.Abrir(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		e := &equipo{id: id, d: d, viaje: viaje, antena: nuevaAntena(t, c.dir)}
		equipos = append(equipos, e)
		cj, err := caja.Nueva(caja.Config{ID: id, Servidor: direccion(e.antena.l.Addr().String()), Diario: d, Repetir: 2 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		cctx, apagar := context.WithCancel(ctx)
		var andando sync.WaitGroup
		andando.Go(func() { _ = cj.Mandar(cctx) })
		defer func() { apagar(); andando.Wait(); d.Cerrar() }()
		midiendo.Go(func() {
			r := rand.New(rand.NewPCG(uint64(n), 9))
			temp := 5.0
			for i := range lecturas {
				if i%40 == 0 {
					temp = []float64{5, 5, 5, 11}[r.IntN(4)]
				}
				h := inicio.Add(time.Duration(i) * 5 * time.Minute)
				if err := cj.Anotar(h, float32(temp-1), float32(temp)); err != nil {
					t.Error(err)
					return
				}
				e.verdad = append(e.verdad, juicio.Lectura{Hora: h.Unix(), Suministro: temp - 1, Retorno: temp})
				time.Sleep(3 * time.Millisecond)
			}
		})
	}

	// Mientras miden, se cae de todo: la señal de cada caja, el servidor MQTT y el receptor.
	r := rand.New(rand.NewPCG(5, 5))
	for i := range 8 {
		e := equipos[r.IntN(len(equipos))]
		e.antena.senal(false)
		if i%3 == 1 {
			c.s.Close()
			time.Sleep(150 * time.Millisecond)
			c.prender(t)
		}
		if i%3 == 2 {
			apagarReceptor()
			time.Sleep(200 * time.Millisecond)
			apagarReceptor = prenderReceptor()
		}
		time.Sleep(500 * time.Millisecond)
		e.antena.senal(true)
	}
	midiendo.Wait()

	esperar(t, 45*time.Second, "que se confirme todo y se revisen los viajes", func() bool {
		for _, e := range equipos {
			if e.d.Confirmada() != lecturas {
				return false
			}
		}
		p, err := a.Pendientes(ctx, false)
		return err == nil && len(p) == 0
	})
	for _, e := range equipos {
		var hay, distintas int
		if err := a.Pool.QueryRow(ctx, `SELECT count(*), count(DISTINCT num) FROM lecturas WHERE caja = $1`, e.id).Scan(&hay, &distintas); err != nil {
			t.Fatal(err)
		}
		if hay != lecturas || distintas != lecturas {
			t.Errorf("%s: %d filas, %d distintas, eran %d", e.id, hay, distintas, lecturas)
		}
		var b []byte
		var tengo juicio.Resultado
		if err := a.Pool.QueryRow(ctx, `SELECT resultado FROM viajes WHERE id = $1`, e.viaje).Scan(&b); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, &tengo); err != nil {
			t.Fatal(err)
		}
		quiero := juicio.Evaluar(e.verdad, regla, inicio.Unix(), inicio.Unix()+lecturas*300)
		if !reflect.DeepEqual(tengo, quiero) {
			t.Errorf("%s: el juicio no coincide con lo que de verdad pasó\n%+v\n%+v", e.id, tengo, quiero)
		}
	}
}

// Muchas lecturas de golpe no deben ahogar al receptor: tienen que salir juntas y llegar sin repetirse.
func TestPonerseAlDiaNoAhoga(t *testing.T) {
	a := base(t)
	ctx := t.Context()
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	c := &central{dir: l.Addr().String()}
	l.Close()
	c.prender(t)
	defer func() { c.s.Close() }()
	a.AltaCaja(ctx, "C1")
	d, err := diario.Abrir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rctx, apagar := context.WithCancel(ctx)
	var g sync.WaitGroup
	defer func() { apagar(); g.Wait(); d.Cerrar() }()
	g.Go(func() { receptor.Correr(rctx, receptor.Config{Servidor: direccion(c.dir), Almacen: a}) })
	cj, _ := caja.Nueva(caja.Config{ID: "C1", Servidor: direccion(c.dir), Diario: d})
	g.Go(func() { cj.Mandar(rctx) })
	time.Sleep(500 * time.Millisecond) // ya con señal, la caja anota lo más rápido que puede
	// La base se atora mientras tanto.
	atorada, err := a.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer atorada.Rollback(context.WithoutCancel(ctx))
	if _, err := atorada.Exec(ctx, `SELECT * FROM cajas FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	for i := range 2000 {
		if err := cj.Anotar(time.Unix(1_760_000_000+int64(i)*300, 0), 4, 5); err != nil {
			t.Fatal(err)
		}
	}
	atorada.Rollback(ctx)
	// Menos que lo que tarda en repetir (30 s): no se debe perder ni un lote.
	esperar(t, 20*time.Second, "la confirmación sin repetir", func() bool { return d.Confirmada() == 2000 })
}

func esperar(t *testing.T, cuanto time.Duration, que string, listo func() bool) {
	t.Helper()
	for limite := time.Now().Add(cuanto); time.Now().Before(limite); time.Sleep(50 * time.Millisecond) {
		if listo() {
			return
		}
	}
	t.Fatalf("se acabó el tiempo esperando %s", que)
}

func lote(serie string, primera uint64, inicio time.Time, temps ...float32) mensaje.Lote {
	l := mensaje.Lote{Serie: serie, Primera: primera, Enviado: time.Now().Unix()}
	for i, v := range temps {
		h := inicio.Add(time.Duration(int(primera)-1+i) * 5 * time.Minute).Unix()
		l.Lecturas = append(l.Lecturas, mensaje.Lectura{Hora: h, Suministro: mensaje.Valor(v - 1), Retorno: mensaje.Valor(v)})
	}
	return l
}

const serieA, serieB = "00000000000000aa", "00000000000000bb"

func TestSoloConfirmaSinSaltos(t *testing.T) {
	a := base(t)
	ctx := t.Context()
	inicio := time.Now().Add(-24 * time.Hour).Truncate(time.Minute)
	if _, err := a.Guardar(ctx, "C9", lote(serieA, 1, inicio, 5)); err != almacen.ErrCajaDesconocida {
		t.Fatal("una caja sin alta no debe guardar:", err)
	}
	a.AltaCaja(ctx, "C9")
	for _, p := range []struct {
		l      mensaje.Lote
		quiero uint64
	}{
		{lote(serieA, 1, inicio, 5, 5, 5), 3},
		{lote(serieA, 6, inicio, 5, 5), 3}, // faltan la 4 y la 5
		{lote(serieA, 1, inicio, 5, 5), 3}, // repetido y viejo
		{lote(serieA, 3, inicio, 5, 5, 5), 5},
		{lote(serieA, 6, inicio, 5, 5), 7},
		{lote(serieB, 1, inicio, 6), 1}, // memoria nueva: vuelve a empezar
	} {
		hasta, err := a.Guardar(ctx, "C9", p.l)
		if err != nil || hasta != p.quiero {
			t.Fatalf("desde %d: confirmó %d, quería %d (%v)", p.l.Primera, hasta, p.quiero, err)
		}
	}
	var n int
	a.Pool.QueryRow(ctx, `SELECT count(*) FROM lecturas`).Scan(&n)
	if n != 8 {
		t.Fatalf("hay %d lecturas, eran 8", n)
	}
}

func TestAvisaAunqueSeSepaTarde(t *testing.T) {
	a := base(t)
	ctx := t.Context()
	inicio := time.Now().Add(-10 * time.Hour).Truncate(time.Minute)
	fin := inicio.Add(100 * time.Minute)
	a.AltaCaja(ctx, "C1")
	id, err := a.NuevoViaje(ctx, almacen.Viaje{Caja: "C1", Carga: "prueba", Regla: regla, Inicio: inicio, Fin: &fin})
	if err != nil {
		t.Fatal(err)
	}
	paso := func(l mensaje.Lote, estado string, avisos int) {
		t.Helper()
		if _, err := a.Guardar(ctx, "C1", l); err != nil {
			t.Fatal(err)
		}
		for range 2 { // revisar de nuevo sin novedades no repite el aviso
			if err := a.Revisar(ctx, id); err != nil {
				t.Fatal(err)
			}
		}
		var e string
		var n int
		a.Pool.QueryRow(ctx, `SELECT resultado->>'estado', (SELECT count(*) FROM avisos) FROM viajes`).Scan(&e, &n)
		if e != estado || n != avisos {
			t.Fatalf("estado %s con %d avisos, quería %s con %d", e, n, estado, avisos)
		}
	}
	ok := []float32{5, 5, 5, 5, 5}
	paso(lote(serieA, 1, inicio, ok...), "duda", 1)
	paso(lote(serieA, 16, inicio, ok...), "duda", 1)
	paso(lote(serieA, 6, inicio, 12, 12, 12, 12, 12, 12, 12, 5, 5, 5), "riesgo", 2)

	// El primer intento falla: se vuelve a mandar el mismo, y en orden.
	var recibidos []almacen.AvisoPendiente
	falla := true
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if falla {
			falla = false
			w.WriteHeader(500)
			return
		}
		var x almacen.AvisoPendiente
		json.NewDecoder(r.Body).Decode(&x)
		recibidos = append(recibidos, x)
	}))
	defer s.Close()
	rctx, apagar := context.WithCancel(ctx)
	var g sync.WaitGroup
	g.Go(func() {
		receptor.Correr(rctx, receptor.Config{Servidor: direccion("127.0.0.1:1"), Almacen: a, AvisarA: s.URL, Revision: 100 * time.Millisecond})
	})
	esperar(t, 10*time.Second, "los avisos", func() bool {
		var n int
		a.Pool.QueryRow(ctx, `SELECT count(*) FROM avisos WHERE entregado IS NULL`).Scan(&n)
		return n == 0
	})
	apagar()
	g.Wait()
	if len(recibidos) != 2 || recibidos[0].Estado != "duda" || recibidos[1].Estado != "riesgo" ||
		!recibidos[1].Paso.Equal(inicio.Add(25*time.Minute)) {
		t.Fatalf("%+v", recibidos)
	}
	t.Log(recibidos[0].Texto, "|", recibidos[1].Texto)
}

// Con TimescaleDB, lo que llega tarde tiene que aparecer también en el resumen por hora.
func TestResumenConDatosTardios(t *testing.T) {
	a := base(t)
	ctx := t.Context()
	if !a.Timescale {
		if os.Getenv("ESCARCHA_TIMESCALE") != "" {
			t.Fatal("aquí debía haber TimescaleDB")
		}
		t.Skip("la base no tiene TimescaleDB")
	}
	refrescar := func() {
		if _, err := a.Pool.Exec(ctx, `CALL refresh_continuous_aggregate('lecturas_hora', now() - INTERVAL '60 days', now() - INTERVAL '1 hour')`); err != nil {
			t.Fatal(err)
		}
	}
	inicio := time.Now().Add(-20 * 24 * time.Hour).Truncate(time.Hour)
	a.AltaCaja(ctx, "C1")
	a.Guardar(ctx, "C1", lote(serieA, 1, inicio, 5, 5))
	refrescar()
	a.Guardar(ctx, "C1", lote(serieA, 3, inicio, 12))
	refrescar()
	var n int
	var peor float64
	if err := a.Pool.QueryRow(ctx, `SELECT lecturas, retorno FROM lecturas_hora WHERE caja = 'C1'`).Scan(&n, &peor); err != nil || n != 3 || peor != 12 {
		t.Fatal(n, peor, err)
	}
	var trozos int
	a.Pool.QueryRow(ctx, `SELECT count(*) FROM timescaledb_information.hypertables WHERE hypertable_name = 'lecturas'`).Scan(&trozos)
	if trozos != 1 {
		t.Fatal("lecturas no es una hipertabla")
	}
}
