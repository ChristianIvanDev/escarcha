// Package almacen guarda las lecturas y revisa los viajes en PostgreSQL con TimescaleDB.
package almacen

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChristianIvanDev/escarcha/aviso"
	"github.com/ChristianIvanDev/escarcha/juicio"
	"github.com/ChristianIvanDev/escarcha/mensaje"
)

//go:embed esquema.sql
var esquema string

//go:embed timescale.sql
var timescale string

var ErrCajaDesconocida = errors.New("la caja no está dada de alta")

type Almacen struct {
	Pool      *pgxpool.Pool
	Timescale bool
	zona      *time.Location
}

// Abrir se conecta y prepara las tablas. Sin TimescaleDB también funciona, con tablas normales.
func Abrir(ctx context.Context, dsn string, zona *time.Location) (*Almacen, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	a := &Almacen{Pool: pool, zona: zona}
	if err := a.preparar(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return a, nil
}

func (a *Almacen) preparar(ctx context.Context) error {
	con, err := a.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer con.Release()
	// Si dos receptores arrancan a la vez, uno espera a que el otro termine de crear las tablas.
	if _, err := con.Exec(ctx, `SELECT pg_advisory_lock(7239401)`); err != nil {
		return err
	}
	defer con.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock(7239401)`)
	if _, err := con.Exec(ctx, esquema); err != nil {
		return err
	}
	if err := con.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_available_extensions WHERE name = 'timescaledb')`).Scan(&a.Timescale); err != nil {
		return err
	}
	if !a.Timescale {
		_, err := con.Exec(ctx, `CREATE OR REPLACE VIEW lecturas_hora AS
			SELECT caja, date_trunc('hour', hora) AS hora, min(suministro) AS suministro, max(retorno) AS retorno, count(*) AS lecturas
			FROM lecturas GROUP BY 1, 2`)
		return err
	}
	for paso := range strings.SplitSeq(timescale, "---\n") { // la vista continua no se puede crear dentro de una transacción
		if _, err := con.Exec(ctx, paso); err != nil {
			return fmt.Errorf("al preparar TimescaleDB: %w", err)
		}
	}
	return nil
}

func (a *Almacen) Cerrar() { a.Pool.Close() }

func (a *Almacen) AltaCaja(ctx context.Context, caja string) error {
	_, err := a.Pool.Exec(ctx, `INSERT INTO cajas (id) VALUES ($1) ON CONFLICT DO NOTHING`, caja)
	return err
}

type Viaje struct {
	Caja, Carga string
	Regla       juicio.Regla
	Inicio      time.Time
	Fin         *time.Time
}

func (a *Almacen) NuevoViaje(ctx context.Context, v Viaje) (id int64, err error) {
	err = a.Pool.QueryRow(ctx, `INSERT INTO viajes (caja, carga, minima, maxima, tolerancia_min, cada_min, inicio, fin)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		v.Caja, v.Carga, v.Regla.Minima, v.Regla.Maxima, v.Regla.Tolerancia/60, v.Regla.Cada/60, v.Inicio, v.Fin).Scan(&id)
	return id, err
}

func (a *Almacen) CerrarViaje(ctx context.Context, id int64, fin time.Time) error {
	r, err := a.Pool.Exec(ctx, `UPDATE viajes SET fin = $2, revisar = true WHERE id = $1`, id, fin)
	if err == nil && r.RowsAffected() == 0 {
		err = fmt.Errorf("no existe el viaje %d", id)
	}
	return err
}

func (a *Almacen) Conexion(ctx context.Context, caja string, conectada bool) error {
	_, err := a.Pool.Exec(ctx, `UPDATE cajas SET conectada = $2, ultima_senal = CASE WHEN $2 THEN now() ELSE ultima_senal END WHERE id = $1`, caja, conectada)
	return err
}

// Guardar mete el lote y devuelve hasta qué lectura ya se tiene todo, sin saltos.
// El número solo sale de aquí cuando la transacción ya quedó: con él, la caja puede olvidar.
func (a *Almacen) Guardar(ctx context.Context, caja string, l mensaje.Lote) (guardado uint64, err error) {
	horas, nums := make([]time.Time, 0, len(l.Lecturas)), make([]int64, 0, len(l.Lecturas))
	sum, ret := make([]*float32, 0, len(l.Lecturas)), make([]*float32, 0, len(l.Lecturas))
	danadas := 0
	var primera, ultima time.Time
	for i, x := range l.Lecturas {
		if x.Hora == 0 {
			danadas++
			continue
		}
		h := time.Unix(x.Hora, 0)
		if primera.IsZero() || h.Before(primera) {
			primera = h
		}
		if h.After(ultima) {
			ultima = h
		}
		horas, nums, sum, ret = append(horas, h), append(nums, int64(l.Primera)+int64(i)), append(sum, x.Suministro), append(ret, x.Retorno)
	}
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		// Esta fila hace fila india con los lotes de la misma caja.
		var antes int64
		err := tx.QueryRow(ctx, `INSERT INTO series (caja, serie, desfase_s) VALUES ($1, $2, $3)
			ON CONFLICT (caja, serie) DO UPDATE SET desfase_s = excluded.desfase_s RETURNING guardado`,
			caja, l.Serie, desfase(l.Enviado)).Scan(&antes)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO lecturas (caja, hora, serie, num, suministro, retorno)
			SELECT $1, h, $2, n, s, r FROM unnest($3::timestamptz[], $4::bigint[], $5::real[], $6::real[]) AS x (h, n, s, r)
			ON CONFLICT DO NOTHING`, caja, l.Serie, horas, nums, sum, ret); err != nil {
			return err
		}
		despues := antes
		// Si el lote empieza más adelante hay un salto: no se confirma y la caja vuelve a mandar desde donde falta.
		if int64(l.Primera) <= antes+1 && int64(l.Ultima()) > antes {
			despues = int64(l.Ultima())
			if _, err := tx.Exec(ctx, `UPDATE series SET guardado = $3, danadas = danadas + $4 WHERE caja = $1 AND serie = $2`,
				caja, l.Serie, despues, danadas); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE cajas SET ultima_senal = now() WHERE id = $1`, caja); err != nil {
			return err
		}
		if len(horas) > 0 {
			if _, err := tx.Exec(ctx, `UPDATE viajes SET revisar = true WHERE caja = $1 AND inicio <= $3 AND (fin IS NULL OR fin > $2)`,
				caja, primera, ultima); err != nil {
				return err
			}
		}
		guardado = uint64(despues)
		return nil
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" {
		return 0, ErrCajaDesconocida
	}
	return guardado, err
}

// desfase es cuánto adelanta el reloj de la caja, en segundos.
func desfase(enviado int64) int32 {
	return int32(max(math.MinInt32, min(math.MaxInt32, enviado-time.Now().Unix())))
}

// Pendientes son los viajes con lecturas nuevas. Con abiertos, también los que siguen en camino:
// ahí el paso del tiempo sin lecturas ya es una noticia.
func (a *Almacen) Pendientes(ctx context.Context, abiertos bool) ([]int64, error) {
	filas, err := a.Pool.Query(ctx, `SELECT id FROM viajes WHERE revisar OR ($1 AND inicio < now() AND (fin IS NULL OR revisado < fin)) ORDER BY id`, abiertos)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, pgx.RowTo[int64])
}

// Revisar vuelve a juzgar un viaje completo y, si cambió algo, deja un aviso en la misma transacción.
func (a *Almacen) Revisar(ctx context.Context, id int64) error {
	return pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		var (
			caja          string
			r             juicio.Regla
			desde, hasta  time.Time
			guardado      []byte
			antes, ahora  juicio.Resultado
			tolera, medir int64
		)
		// Se bloquea antes de leer. Un lote que entre después vuelve a marcar el viaje en cuanto se suelte.
		err := tx.QueryRow(ctx, `SELECT caja, minima::float8, maxima::float8, tolerancia_min, cada_min, inicio, least(now(), fin), resultado
			FROM viajes WHERE id = $1 FOR UPDATE SKIP LOCKED`, id).Scan(&caja, &r.Minima, &r.Maxima, &tolera, &medir, &desde, &hasta, &guardado)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // lo está revisando otro receptor
		}
		if err != nil {
			return err
		}
		r.Tolerancia, r.Cada = tolera*60, medir*60
		if err := json.Unmarshal(guardado, &antes); err != nil {
			return err
		}
		ls, err := leer(ctx, tx, caja, desde, hasta)
		if err != nil {
			return err
		}
		ahora = juicio.Evaluar(ls, r, desde.Unix(), hasta.Unix())
		nuevo, err := json.Marshal(ahora)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE viajes SET resultado = $2, revisado = now(), revisar = false WHERE id = $1`, id, nuevo); err != nil {
			return err
		}
		if av := aviso.Comparar(antes, ahora, r, a.zona); av != nil {
			_, err = tx.Exec(ctx, `INSERT INTO avisos (viaje, paso, estado, texto) VALUES ($1, $2, $3, $4)`, id, time.Unix(av.Desde, 0), av.Estado, av.Texto)
		}
		return err
	})
}

func leer(ctx context.Context, tx pgx.Tx, caja string, desde, hasta time.Time) ([]juicio.Lectura, error) {
	filas, err := tx.Query(ctx, `SELECT hora, suministro, retorno FROM lecturas WHERE caja = $1 AND hora >= $2 AND hora < $3`, caja, desde, hasta)
	if err != nil {
		return nil, err
	}
	var ls []juicio.Lectura
	var h time.Time
	var s, r *float32
	_, err = pgx.ForEachRow(filas, []any{&h, &s, &r}, func() error {
		ls = append(ls, juicio.Lectura{Hora: h.Unix(), Suministro: numero(s), Retorno: numero(r)})
		return nil
	})
	return ls, err
}

func numero(v *float32) float64 {
	if v == nil {
		return math.NaN()
	}
	return float64(*v)
}

type AvisoPendiente struct {
	ID     int64     `json:"id"`
	Viaje  int64     `json:"viaje"`
	Caja   string    `json:"caja"`
	Carga  string    `json:"carga"`
	Estado string    `json:"estado"`
	Texto  string    `json:"texto"`
	Paso   time.Time `json:"paso"`
	Supo   time.Time `json:"supo"`
}

// Entregar pasa cada aviso pendiente a mandar, en orden, y lo da por entregado solo si no falló.
// Si algo se cae en medio se repite, así que quien recibe debe fijarse en el id.
func (a *Almacen) Entregar(ctx context.Context, mandar func(AvisoPendiente) error) error {
	for {
		filas, err := a.Pool.Query(ctx, `SELECT a.id, a.viaje, v.caja, v.carga, a.estado, a.texto, a.paso, a.supo
			FROM avisos a JOIN viajes v ON v.id = a.viaje WHERE a.entregado IS NULL ORDER BY a.id LIMIT 50`)
		if err != nil {
			return err
		}
		avisos, err := pgx.CollectRows(filas, pgx.RowToStructByPos[AvisoPendiente])
		if err != nil || len(avisos) == 0 {
			return err
		}
		for _, x := range avisos {
			if err := mandar(x); err != nil {
				return fmt.Errorf("aviso %d: %w", x.ID, err)
			}
			if _, err := a.Pool.Exec(ctx, `UPDATE avisos SET entregado = now() WHERE id = $1`, x.ID); err != nil {
				return err
			}
		}
	}
}
