// Package receptor escucha a las cajas, guarda lo que mandan y revisa los viajes.
package receptor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/eclipse/paho.golang/autopaho"
	"github.com/eclipse/paho.golang/paho"

	"github.com/ChristianIvanDev/escarcha/almacen"
	"github.com/ChristianIvanDev/escarcha/mensaje"
)

const manos = 4 // cuántas cajas se atienden a la vez

type Config struct {
	Servidor       *url.URL
	Usuario, Clave string
	Almacen        *almacen.Almacen
	// AvisarA es la dirección que recibe los avisos. Vacía, solo quedan en la base.
	AvisarA string
	// Cada cuánto se revisan los viajes en camino aunque no llegue nada.
	Revision time.Duration
}

type entrada struct {
	caja, cual string
	cuerpo     []byte
}

// Correr trabaja hasta que se cancele el contexto.
func Correr(ctx context.Context, cfg Config) error {
	if cfg.Revision == 0 {
		cfg.Revision = 30 * time.Second
	}
	colas := make([]chan entrada, manos)
	for i := range colas {
		colas[i] = make(chan entrada, 64)
	}
	hayNuevas := make(chan struct{}, 1)

	cm, err := autopaho.NewConnection(ctx, autopaho.ClientConfig{
		ServerUrls:                    []*url.URL{cfg.Servidor},
		KeepAlive:                     20,
		CleanStartOnInitialConnection: true,
		ReconnectBackoff:              autopaho.NewExponentialBackoff(500*time.Millisecond, 15*time.Second, time.Second, 1.6),
		ConnectUsername:               cfg.Usuario,
		ConnectPassword:               []byte(cfg.Clave),
		OnConnectError:                func(err error) { slog.Warn("sin servidor MQTT", "error", err) },
		OnConnectionUp: func(cm *autopaho.ConnectionManager, _ *paho.Connack) {
			go func() {
				_, err := cm.Subscribe(ctx, &paho.Subscribe{Subscriptions: []paho.SubscribeOptions{
					{Topic: mensaje.Tema("+", "lecturas"), QoS: 1}, {Topic: mensaje.Tema("+", "conexion"), QoS: 1}}})
				if err != nil {
					slog.Error("no se pudo escuchar a las cajas", "error", err)
					return
				}
				slog.Info("escuchando a las cajas")
			}()
		},
		ClientConfig: paho.ClientConfig{
			ClientID: "receptor-" + strconv.FormatInt(time.Now().UnixNano(), 36),
			OnPublishReceived: []func(paho.PublishReceived) (bool, error){func(p paho.PublishReceived) (bool, error) {
				caja, cual, ok := mensaje.Partir(p.Packet.Topic)
				if !ok {
					return true, nil
				}
				// Cada caja va siempre a la misma mano, para respetar su orden.
				h := fnv.New32a()
				h.Write([]byte(caja))
				// Si no cabe se suelta: sin confirmación, la caja lo vuelve a mandar.
				select {
				case colas[h.Sum32()%manos] <- entrada{caja, cual, p.Packet.Payload}:
				default:
					slog.Warn("vamos atrasados, la caja lo mandará de nuevo", "caja", caja)
				}
				return true, nil
			}},
		},
	})
	if err != nil {
		return err
	}

	var g sync.WaitGroup
	for _, cola := range colas {
		g.Go(func() {
			for {
				select {
				case <-ctx.Done():
					return
				case e := <-cola:
					if err := atender(ctx, cfg, cm, e); err != nil {
						slog.Warn("no se guardó", "caja", e.caja, "error", err)
						continue
					}
					select {
					case hayNuevas <- struct{}{}:
					default:
					}
				}
			}
		})
	}
	g.Go(func() { revisar(ctx, cfg, hayNuevas) })
	g.Wait()
	fin, cancelar := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancelar()
	_ = cm.Disconnect(fin)
	return nil
}

func atender(ctx context.Context, cfg Config, cm *autopaho.ConnectionManager, e entrada) error {
	ctx, cancelar := context.WithTimeout(ctx, 15*time.Second)
	defer cancelar()
	switch e.cual {
	case "conexion":
		return cfg.Almacen.Conexion(ctx, e.caja, string(e.cuerpo) == "si")
	case "lecturas":
		l, err := mensaje.LeerLote(e.cuerpo)
		if err != nil {
			return err
		}
		hasta, err := cfg.Almacen.Guardar(ctx, e.caja, l)
		if err != nil {
			return err
		}
		b, err := json.Marshal(mensaje.Guardado{Serie: l.Serie, Hasta: hasta})
		if err != nil {
			return err
		}
		_, err = cm.Publish(ctx, &paho.Publish{Topic: mensaje.Tema(e.caja, "guardado"), Payload: b, QoS: 1, Retain: true})
		return err
	}
	return nil
}

func revisar(ctx context.Context, cfg Config, hayNuevas <-chan struct{}) {
	reloj := time.NewTicker(cfg.Revision)
	defer reloj.Stop()
	abiertos := true
	for {
		ids, err := cfg.Almacen.Pendientes(ctx, abiertos)
		for _, id := range ids {
			err = errors.Join(err, cfg.Almacen.Revisar(ctx, id))
		}
		if cfg.AvisarA != "" {
			err = errors.Join(err, cfg.Almacen.Entregar(ctx, func(a almacen.AvisoPendiente) error { return avisar(ctx, cfg.AvisarA, a) }))
		}
		if err != nil && ctx.Err() == nil {
			slog.Warn("no se pudo revisar; se intenta otra vez", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-hayNuevas:
			abiertos = false
		case <-reloj.C:
			abiertos = true
		}
	}
}

var cliente = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func avisar(ctx context.Context, a string, x almacen.AvisoPendiente) error {
	b, err := json.Marshal(x)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", strconv.FormatInt(x.ID, 10))
	r, err := cliente.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode/100 != 2 {
		return fmt.Errorf("contestó %d", r.StatusCode)
	}
	return nil
}
