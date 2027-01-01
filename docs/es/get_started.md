---
title: Primeros pasos
description: "Crea tu primer servidor en tiempo real con Nano usando componentes, manejadores, sesiones, grupos y middlewares."
group: start
order: 10
---

# Primeros pasos con Nano

Esta guía te acompaña en la creación de un servidor completo en tiempo real con Nano: una sala de chat sobre WebSocket y TCP que pone en práctica las primitivas esenciales de Nano —componentes, manejadores, sesiones, grupos, middlewares y gestión ordenada de errores.

## Requisitos previos

- **Go 1.26 o superior**
- Conocimientos básicos de módulos de Go

Puedes encontrar una versión completa y ejecutable de este tutorial en [`examples/demo/chat`](../../examples/demo/chat).

## Instalación

```bash
go get github.com/nano-ecosystem/nano
```

Para crear en segundos la estructura inicial de un proyecto con `nano.yaml`, middleware, sondas de salud y pruebas unitarias, también puedes instalar la [CLI oficial `nano`](./cli.md):

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano init --template standalone mygame
```

## Conceptos básicos

### Componente

Una aplicación en Nano se ensambla a partir de **componentes** poco acoplados. Cada componente implementa `component.Component`, que expone cuatro hooks de ciclo de vida:

- `Init()` — se ejecuta al iniciar, antes de que el servidor acepte tráfico de clientes.
- `AfterInit()` — se ejecuta después de que todos los componentes registrados hayan completado `Init()`.
- `BeforeShutdown()` — se ejecuta en orden inverso al de registro cuando el servidor inicia el cierre.
- `Shutdown()` — se ejecuta en orden inverso al de registro una vez finalizados todos los hooks `BeforeShutdown()`.

Incrusta `component.Base` para heredar implementaciones vacías por defecto y sobrescribe únicamente los hooks que necesites:

```go
type Room struct {
	component.Base
	group *nano.Group
}
```

### Manejador

Un **manejador** (handler) es un método exportado en un componente que procesa los mensajes de los clientes. Nano descubre los manejadores automáticamente por reflexión cuando un método coincide con alguna de estas dos firmas:

```go
// Manejador con carga útil tipada (deserializada automáticamente con el Serializer configurado)
func (r *Room) Message(s *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

// Manejador con carga útil sin procesar (recibe directamente los bytes de la red)
func (r *Room) Ping(s *session.Session, raw []byte) error {
	return s.Response(raw)
}
```

De forma predeterminada, Nano utiliza Protocol Buffers (`serialize/protobuf`). Pasa `nano.WithSerializer(json.NewSerializer())` para usar JSON.

### Ruta

Una **ruta** identifica un manejador o un evento push:

- **Rutas de cliente a servidor**: utilizan el formato `<Servicio>.<Manejador>` (por ejemplo, `room.message` o `Room.Message`). Puedes personalizar los nombres mediante `component.WithName` y `component.WithNameFunc`.
- **Rutas de servidor a cliente**: identifican eventos push procesados por los clientes (por ejemplo, `onMessage`, `onNewUser`).

### Sesión

Un valor `*session.Session` representa una conexión activa de un cliente y proporciona:

- Un ID Snowflake único globalmente (`s.ID()`) y vinculación opcional de usuario (`s.Bind(uid)` / `s.UID()`).
- Almacenamiento clave-valor por conexión seguro para concurrencia (`s.Set`, `s.String`, `s.Int64`, `s.State`, `s.Restore`).
- Mensajería hacia el cliente (`s.Response`, `s.Push`, `s.Kick("reason")`) y RPC en clúster (`s.Call`, `s.RPC`, `s.Sync`).
- Hooks globales de ciclo de vida (`session.Lifetime.OnClosed`, `session.Lifetime.OnBound`).

### Grupo

Un `*nano.Group` mantiene un conjunto nombrado de sesiones para distribuir mensajes de forma eficiente mediante `Broadcast` y `Multicast` filtrado. Las cargas útiles se serializan una sola vez por llamada y se envían a todas las sesiones coincidentes. En modo clúster, los envíos dirigidos a sesiones alojadas en un mismo nodo Gate se agrupan automáticamente en una sola llamada RPC por lotes (`HandleBatchPush`).

### Tipos de mensaje

| Tipo | Dirección | Descripción |
| --- | --- | --- |
| **Request** | Cliente -> Servidor | Correlacionado por ID de mensaje; el servidor responde mediante `s.Response(v)`. |
| **Response** | Servidor -> Cliente | Responde a una solicitud `Request` del cliente con el mismo ID de mensaje. |
| **Notify** | Cliente -> Servidor | Mensaje de disparo y olvido que no espera respuesta. |
| **Push** | Servidor -> Cliente | Evento iniciado por el servidor enviado con `s.Push`, `Group.Broadcast` o `Group.Multicast`. |

## Construcción de un servidor de chat

El siguiente ejemplo acepta clientes TCP puro y WebSocket en el mismo puerto `:3250` mediante `nano.WithHybridTransport(true)`, registra la latencia de los manejadores con `nano.WithMiddleware` y devuelve errores estructurados mediante `nano.WithErrorHandler`:

```go
package main

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/serialize/json"
	"github.com/nano-ecosystem/nano/session"
)

type (
	Room struct {
		component.Base
		group *nano.Group
		timer *scheduler.Timer
	}

	UserMessage struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}

	NewUser struct {
		Content string `json:"content"`
	}

	AllMembers struct {
		Members []int64 `json:"members"`
	}

	JoinResponse struct {
		Code   int    `json:"code"`
		Result string `json:"result"`
	}

	ErrorResponse struct {
		Error string `json:"error"`
	}
)

func NewRoom() *Room {
	return &Room{group: nano.NewGroup("room")}
}

func (r *Room) AfterInit() {
	session.Lifetime.OnClosed(func(s *session.Session) {
		_ = r.group.Leave(s)
	})
	r.timer = scheduler.NewTimer(time.Minute, func() {
		log.Printf("active room members: %d", r.group.Count())
	})
}

func (r *Room) BeforeShutdown() {
	if r.timer != nil {
		r.timer.Stop()
	}
}

func (r *Room) Join(s *session.Session, _ []byte) error {
	if err := s.Bind(s.ID()); err != nil {
		return err
	}
	if err := s.Push("onMembers", &AllMembers{Members: r.group.Members()}); err != nil {
		return err
	}
	if err := r.group.Broadcast("onNewUser", &NewUser{
		Content: fmt.Sprintf("User %d joined the room", s.UID()),
	}); err != nil {
		return err
	}
	if err := r.group.Add(s); err != nil {
		return err
	}
	return s.Response(&JoinResponse{Result: "success"})
}

func (r *Room) Message(_ *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

func main() {
	components := &component.Components{}
	components.Register(
		NewRoom(),
		component.WithName("room"),
		component.WithNameFunc(strings.ToLower),
	)

	nano.Listen(":3250",
		nano.WithHybridTransport(true),
		nano.WithWSPath("/nano"),
		nano.WithCheckOriginFunc(func(_ *http.Request) bool { return true }),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithComponents(components),
		nano.WithHealthAddr(":18080"),
		nano.WithMiddleware(func(next pipeline.HandlerFunc) pipeline.HandlerFunc {
			return func(s *session.Session, msg *pipeline.Message) error {
				start := time.Now()
				err := next(s, msg)
				log.Printf("route=%s sid=%d duration=%s err=%v", msg.Route, s.ID(), time.Since(start), err)
				return err
			}
		}),
		nano.WithErrorHandler(func(s *session.Session, _ string, err error) {
			if s.LastMid() > 0 {
				_ = s.Response(&ErrorResponse{Error: err.Error()})
			}
		}),
	)
}
```

## Cómo probar tu servidor

Puedes conectarte a este servidor desde cualquier SDK WebSocket/TCP compatible con Pomelo o directamente desde Go utilizando el cliente de pruebas multitransporte de Nano (`tests/e2e/client`):

```go
ctx := context.Background()
c, err := client.DialWS(ctx, "ws://127.0.0.1:3250/nano")
// o sobre TCP puro en exactamente el mismo puerto:
// c, err := client.DialTCP(ctx, "127.0.0.1:3250")
```

Verifica el diagnóstico en tiempo de ejecución en cualquier momento a través del servidor de salud configurado con `nano.WithHealthAddr(":18080")`:

```bash
curl http://127.0.0.1:18080/healthz
curl http://127.0.0.1:18080/readyz
curl http://127.0.0.1:18080/stats
```

## Próximos pasos

- Lee [Nano CLI](./cli.md) para crear proyectos independientes o clústeres multinodo y ejecutarlos localmente con `nano dev` y `nano stats`.
- Lee [Patrones de diseño](./design_patterns.md) para dominar la planificación en una sola goroutine, la E/S asíncrona, `LocalScheduler` y `KeyedQueue`.
- Lee [Protocolo de comunicación](./communication_protocol.md) y [Compresión de rutas](./route_compression.md) para comprender el formato binario de paquetes.
- Lee [Clúster distribuido](./clustering.md) para escalar mediante nodos Coordinator, Gate y Backend.
