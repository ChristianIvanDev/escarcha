// receptor guarda lo que mandan las cajas y avisa cuando una carga pudo estar en riesgo.
//
//	receptor                                                     escuchar
//	receptor viaje -caja C1 -carga Aguacate -minima 4 -maxima 8  empezar un viaje
//	receptor cerrar 12                                           terminar el viaje 12
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/ChristianIvanDev/escarcha/almacen"
	"github.com/ChristianIvanDev/escarcha/juicio"
	"github.com/ChristianIvanDev/escarcha/mensaje"
	"github.com/ChristianIvanDev/escarcha/receptor"
)

func main() {
	if err := correr(); err != nil {
		slog.Error("el receptor se detuvo", "error", err)
		os.Exit(1)
	}
}

func correr() error {
	ctx, soltar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer soltar()
	zona, err := time.LoadLocation(ambiente("ESCARCHA_ZONA", "America/Mexico_City"))
	if err != nil {
		return err
	}
	a, err := almacen.Abrir(ctx, os.Getenv("ESCARCHA_DSN"), zona)
	if err != nil {
		return err
	}
	defer a.Cerrar()
	if !a.Timescale {
		slog.Warn("la base no tiene TimescaleDB; se usan tablas normales")
	}
	if len(os.Args) < 2 {
		u, err := url.Parse(ambiente("ESCARCHA_MQTT", "mqtt://127.0.0.1:1883"))
		if err != nil {
			return err
		}
		return receptor.Correr(ctx, receptor.Config{Servidor: u, Usuario: ambiente("ESCARCHA_USUARIO", "receptor"),
			Clave: os.Getenv("ESCARCHA_CLAVE"), Almacen: a, AvisarA: os.Getenv("ESCARCHA_AVISAR_A")})
	}
	switch os.Args[1] {
	case "viaje":
		return viaje(ctx, a, os.Args[2:])
	case "cerrar":
		if len(os.Args) == 3 {
			if id, err := strconv.ParseInt(os.Args[2], 10, 64); err == nil {
				return a.CerrarViaje(ctx, id, time.Now())
			}
		}
	}
	return errors.New("se usa «receptor», «receptor viaje -caja C1 -minima 4 -maxima 8» o «receptor cerrar 12»")
}

func viaje(ctx context.Context, a *almacen.Almacen, args []string) error {
	f := flag.NewFlagSet("viaje", flag.ContinueOnError)
	caja := f.String("caja", "", "caja que va en el contenedor; si es nueva se da de alta")
	carga := f.String("carga", "Sin nombre", "qué lleva")
	minima := f.Float64("minima", 0, "temperatura mínima del aire que entra")
	maxima := f.Float64("maxima", 0, "temperatura máxima del aire que regresa")
	tolerancia := f.Duration("tolerancia", 30*time.Minute, "cuánto puede estar fuera de rango")
	cada := f.Duration("cada", 5*time.Minute, "cada cuánto mide la caja")
	hace := f.Duration("hace", 0, "el viaje empezó hace este tiempo")
	if err := f.Parse(args); err != nil {
		return err
	}
	if !mensaje.CajaValida(*caja) || *maxima <= *minima || *tolerancia < time.Minute || *cada < time.Minute {
		return errors.New("faltan la caja o los límites, o la máxima no es mayor que la mínima")
	}
	if err := a.AltaCaja(ctx, *caja); err != nil {
		return err
	}
	id, err := a.NuevoViaje(ctx, almacen.Viaje{Caja: *caja, Carga: *carga, Inicio: time.Now().Add(-*hace),
		Regla: juicio.Regla{Minima: *minima, Maxima: *maxima, Tolerancia: int64(tolerancia.Seconds()), Cada: int64(cada.Seconds())}})
	if err == nil {
		fmt.Println("viaje", id)
	}
	return err
}

func ambiente(nombre, si string) string {
	if v := os.Getenv(nombre); v != "" {
		return v
	}
	return si
}
