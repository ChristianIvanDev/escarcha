// Package caja manda las lecturas del diario hasta que el receptor confirma que las guardó.
package caja

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"time"

	"github.com/eclipse/paho.golang/autopaho"
	"github.com/eclipse/paho.golang/paho"

	"github.com/ChristianIvanDev/escarcha/diario"
	"github.com/ChristianIvanDev/escarcha/mensaje"
)

type Config struct {
	ID       string
	Servidor *url.URL
	Clave    string
	Diario   *diario.Diario
	// Repetir es cuánto se espera la confirmación antes de volver a mandar.
	Repetir time.Duration
}

type Caja struct {
	cfg       Config
	despertar chan struct{}
	conexion  *autopaho.ConnectionManager
}

func Nueva(cfg Config) (*Caja, error) {
	if !mensaje.CajaValida(cfg.ID) {
		return nil, errors.New("el nombre de la caja lleva solo letras, números y guiones, hasta 32")
	}
	if cfg.Repetir == 0 {
		cfg.Repetir = 30 * time.Second
	}
	return &Caja{cfg: cfg, despertar: make(chan struct{}, 1)}, nil
}

// Anotar guarda la lectura en disco. Con señal o sin ella, desde aquí ya no se pierde.
func (c *Caja) Anotar(hora time.Time, suministro, retorno float32) error {
	_, err := c.cfg.Diario.Anotar(hora.Unix(), suministro, retorno)
	c.avisar()
	return err
}

func (c *Caja) avisar() {
	select {
	case c.despertar <- struct{}{}:
	default:
	}
}

// Mandar trabaja hasta que se cancele el contexto. Se reconecta sola.
func (c *Caja) Mandar(ctx context.Context) error {
	arriba := make(chan struct{}, 1)
	tema := mensaje.Tema(c.cfg.ID, "conexion")
	cfg := autopaho.ClientConfig{
		ServerUrls:                    []*url.URL{c.cfg.Servidor},
		KeepAlive:                     20,
		CleanStartOnInitialConnection: true,
		ReconnectBackoff:              autopaho.NewExponentialBackoff(500*time.Millisecond, 30*time.Second, time.Second, 1.6),
		ConnectTimeout:                10 * time.Second,
		ConnectUsername:               c.cfg.ID,
		ConnectPassword:               []byte(c.cfg.Clave),
		WillMessage:                   &paho.WillMessage{Topic: tema, Payload: []byte("no"), QoS: 1, Retain: true},
		OnConnectionUp: func(cm *autopaho.ConnectionManager, _ *paho.Connack) {
			slog.Info("con señal", "caja", c.cfg.ID)
			go func() {
				if _, err := cm.Subscribe(ctx, &paho.Subscribe{Subscriptions: []paho.SubscribeOptions{{Topic: mensaje.Tema(c.cfg.ID, "guardado"), QoS: 1}}}); err != nil {
					slog.Warn("no se pudo escuchar la confirmación", "error", err)
				}
				_, _ = cm.Publish(ctx, &paho.Publish{Topic: tema, Payload: []byte("si"), QoS: 1, Retain: true})
				select {
				case arriba <- struct{}{}:
				default:
				}
			}()
		},
		OnConnectionDown: func() bool { slog.Info("sin señal", "caja", c.cfg.ID); return true },
		ClientConfig: paho.ClientConfig{
			ClientID: "caja-" + c.cfg.ID,
			OnPublishReceived: []func(paho.PublishReceived) (bool, error){func(p paho.PublishReceived) (bool, error) {
				c.confirmar(p.Packet.Payload)
				return true, nil
			}},
		},
	}
	cm, err := autopaho.NewConnection(ctx, cfg)
	if err != nil {
		return err
	}
	c.conexion = cm

	enviada, avance, vista := c.cfg.Diario.Confirmada(), time.Now(), c.cfg.Diario.Confirmada()
	// Último número de cada lote que salió y nadie ha confirmado.
	var enCamino []uint64
	reloj := time.NewTicker(c.cfg.Repetir / 4)
	defer reloj.Stop()
	for {
		if ok := c.cfg.Diario.Confirmada(); ok > vista {
			vista, avance, enviada = ok, time.Now(), max(enviada, ok)
		}
		enCamino = slices.DeleteFunc(enCamino, func(n uint64) bool { return n <= vista })
		if time.Since(avance) > c.cfg.Repetir {
			enviada, avance, enCamino = vista, time.Now(), nil // nadie confirmó: desde el principio
		}
		// Con cuatro lotes en camino se espera. Así no se ahoga al receptor, y lo que se junta sale en un solo lote.
		if len(enCamino) < 4 {
			hay, err := c.lote(ctx, cm, enviada+1)
			if err == nil && hay > 0 {
				if enviada == vista {
					avance = time.Now()
				}
				enviada += uint64(hay)
				enCamino = append(enCamino, enviada)
				continue
			}
			if err != nil && ctx.Err() == nil && !errors.Is(err, autopaho.ConnectionDownError) {
				slog.Warn("no salió el lote", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			fin, cancelar := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
			defer cancelar()
			_, _ = cm.Publish(fin, &paho.Publish{Topic: tema, Payload: []byte("no"), QoS: 1, Retain: true})
			_ = cm.Disconnect(fin)
			return nil
		case <-arriba:
			enviada, avance, enCamino = c.cfg.Diario.Confirmada(), time.Now(), nil
		case <-c.despertar:
		case <-reloj.C:
		}
	}
}

func (c *Caja) lote(ctx context.Context, cm *autopaho.ConnectionManager, desde uint64) (int, error) {
	es, err := c.cfg.Diario.Desde(desde, mensaje.MaxLecturas)
	if err != nil || len(es) == 0 {
		return 0, err
	}
	l := mensaje.Lote{Serie: c.cfg.Diario.Serie(), Primera: es[0].Num, Enviado: time.Now().Unix()}
	for _, e := range es {
		l.Lecturas = append(l.Lecturas, mensaje.Lectura{Hora: e.Hora, Suministro: mensaje.Valor(e.Suministro), Retorno: mensaje.Valor(e.Retorno)})
	}
	b, err := json.Marshal(l)
	if err != nil {
		return 0, err
	}
	ctx, cancelar := context.WithTimeout(ctx, c.cfg.Repetir)
	defer cancelar()
	if _, err := cm.Publish(ctx, &paho.Publish{Topic: mensaje.Tema(c.cfg.ID, "lecturas"), Payload: b, QoS: 1}); err != nil {
		return 0, err
	}
	return len(es), nil
}

func (c *Caja) confirmar(b []byte) {
	var g mensaje.Guardado
	// Si es de otra memoria, esa numeración no es la nuestra.
	if err := json.Unmarshal(b, &g); err != nil || g.Serie != c.cfg.Diario.Serie() {
		return
	}
	if err := c.cfg.Diario.Confirmar(g.Hasta); err != nil {
		slog.Error("no se pudo anotar la confirmación", "error", fmt.Errorf("diario: %w", err))
	}
	c.avisar()
}
