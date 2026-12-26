// caja lee un sensor, guarda cada medida en disco y la manda cuando hay señal.
//
// El sensor es cualquier programa que escriba una línea «suministro retorno» por medida:
//
//	leer-sensor | caja
//
// Con -simular no hace falta sensor.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ChristianIvanDev/escarcha/caja"
	"github.com/ChristianIvanDev/escarcha/diario"
	"github.com/ChristianIvanDev/escarcha/simulado"
)

func main() {
	if err := correr(); err != nil {
		slog.Error("la caja se detuvo", "error", err)
		os.Exit(1)
	}
}

func correr() error {
	id := flag.String("id", os.Getenv("ESCARCHA_CAJA"), "nombre de la caja")
	servidor := flag.String("mqtt", ambiente("ESCARCHA_MQTT", "mqtt://127.0.0.1:1883"), "servidor MQTT (mqtt:// o mqtts://)")
	carpeta := flag.String("datos", ambiente("ESCARCHA_DATOS", "datos"), "carpeta del diario")
	simular := flag.Bool("simular", false, "usar un contenedor simulado en vez de un sensor")
	consigna := flag.Float64("consigna", 5, "simulado: temperatura a la que enfría")
	antes := flag.Duration("antes", 0, "simulado: empezar con este viaje ya andado")
	falla := flag.String("falla", "", "simulado: apagar el equipo en el camino, «desde,duración» (30h,4h)")
	cada := flag.Duration("cada", 5*time.Minute, "simulado: cada cuánto mide")
	flag.Parse()

	u, err := url.Parse(*servidor)
	if err != nil {
		return err
	}
	d, err := diario.Abrir(*carpeta)
	if err != nil {
		return err
	}
	defer d.Cerrar()
	c, err := caja.Nueva(caja.Config{ID: *id, Servidor: u, Clave: os.Getenv("ESCARCHA_CLAVE"), Diario: d})
	if err != nil {
		return err
	}
	ctx, soltar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer soltar()
	medidas := make(chan error, 1)
	go func() {
		if *simular {
			medidas <- medirSimulado(ctx, c, d, *consigna, *cada, *antes, *falla)
		} else {
			medidas <- medirEntrada(c)
		}
	}()
	mandar := make(chan error, 1)
	go func() { mandar <- c.Mandar(ctx) }()
	for {
		select {
		case err := <-medidas:
			if err != nil {
				return err
			}
			medidas = nil // se acabaron las medidas; se sigue mandando lo que falte
		case err := <-mandar:
			return err
		}
	}
}

func medirEntrada(c *caja.Caja) error {
	lineas := bufio.NewScanner(os.Stdin)
	for lineas.Scan() {
		v := [2]float32{float32(math.NaN()), float32(math.NaN())}
		for i, campo := range strings.Fields(lineas.Text()) {
			if i < 2 {
				if n, err := strconv.ParseFloat(campo, 32); err == nil {
					v[i] = float32(n)
				}
			}
		}
		if err := c.Anotar(time.Now(), v[0], v[1]); err != nil {
			return err
		}
	}
	return lineas.Err()
}

func medirSimulado(ctx context.Context, c *caja.Caja, d *diario.Diario, consigna float64, cada, antes time.Duration, falla string) error {
	desde, dura := time.Duration(-1), time.Duration(0)
	if falla != "" {
		a, b, _ := strings.Cut(falla, ",")
		var err1, err2 error
		desde, err1 = time.ParseDuration(a)
		dura, err2 = time.ParseDuration(b)
		if err1 != nil || err2 != nil {
			return fmt.Errorf("-falla lleva «desde,duración», por ejemplo 30h,4h")
		}
	}
	s := simulado.Nuevo(consigna, uint64(len(d.Serie()))+uint64(d.Serie()[0]))
	paso := func(andado time.Duration, hora time.Time) error {
		s.Pasar(int(cada.Minutes()), desde < 0 || andado < desde || andado >= desde+dura)
		sum, ret := s.Medir()
		return c.Anotar(hora, sum, ret)
	}
	if d.Ultima() > 0 {
		antes = 0 // ya había empezado
	}
	inicio := time.Now().Add(-antes).Truncate(cada)
	hora := inicio
	for ; hora.Before(time.Now()); hora = hora.Add(cada) {
		if ctx.Err() != nil {
			return nil
		}
		if err := paso(hora.Sub(inicio), hora); err != nil {
			return err
		}
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Until(hora)):
			if err := paso(hora.Sub(inicio), hora); err != nil {
				return err
			}
			hora = hora.Add(cada)
		}
	}
}

func ambiente(nombre, si string) string {
	if v := os.Getenv(nombre); v != "" {
		return v
	}
	return si
}
