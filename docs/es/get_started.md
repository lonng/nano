---
title: Primeros pasos
description: "Crea tu primer servidor en tiempo real con Nano usando componentes, manejadores, sesiones, grupos y middlewares."
group: start
order: 10
---

# Primeros pasos con Nano

Esta guía te acompaña en la creación de un servidor completo en tiempo real con Nano: una sala de chat sobre WebSocket y TCP que pone en práctica las primitivas esenciales de Nano —componentes, manejadores canónicos de 3 argumentos, sesiones, grupos, middlewares, pruebas unitarias con `nanotest` y gestión ordenada de errores.

## Requisitos previos

- **Go 1.26 o superior**
- Conocimientos básicos de módulos de Go

Puedes encontrar una versión completa y ejecutable de este tutorial en [`examples/demo/chat`](../../examples/demo/chat).

## Instalación

```bash
go get github.com/nano-ecosystem/nano
```

Para crear en segundos la estructura inicial de un proyecto con `nano.yaml`, middleware, sondas de salud y pruebas unitarias con `nanotest`, también puedes instalar la [CLI oficial `nano`](./cli.md):

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano init --template unified mygame
```

## Conceptos básicos

### Componente

Una aplicación en Nano se ensambla a partir de **componentes** poco acoplados. Cada componente implementa `component.Component`, que expone cuatro hooks de ciclo de vida:

- `Init()` — se ejecuta al iniciar, antes de que el servidor acepte tráfico de clientes.
- `AfterInit()` — se ejecuta después de que todos los componentes registrados hayan completado `Init()`.
- `BeforeShutdown()` — se ejecuta en orden inverso al de registro cuando el servidor inicia el cierre.
- `Shutdown()` — se ejecuta en orden inverso al de registro una vez finalizados todos los hooks `BeforeShutdown()`.

Incrusta `component.Base` para heredar implementaciones vacías por defecto y sobrescribe únicamente los hooks que necesites. Si tu componente rastrea estado por sesión (como membresías de sala o mapas de jugadores), implementa `component.SessionCloser` (`OnSessionClosed(s *session.Session)`) para que la limpieza al desconectarse se ejecute automáticamente en el **propio carril del planificador** del componente sin mutex manuales:

```go
type Room struct {
	component.Base
	group *nano.Group
}

func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}
```

Registra componentes de forma individual con `nano.WithComponent(comp, opts...)`, o agrúpalos en un `component.NewRegistry()` y pásalo mediante `nano.WithRegistry(reg)`.

### Manejador

Un **manejador** (handler) es un método exportado en un componente que procesa los mensajes de los clientes. Nano descubre los manejadores automáticamente por reflexión cuando un método coincide con alguna de las cuatro firmas canónicas de 3 argumentos:

```go
// Manejador de solicitud/respuesta: devolver (*Resp, error) responde automáticamente
// usando el ID de mensaje de solicitud inmutable transportado en ctx.
func (r *Room) Join(ctx context.Context, s *session.Session, req *JoinReq) (*JoinResp, error) {
	return &JoinResp{Result: "success"}, nil
}

// Manejador Notify (o de respuesta manual): devuelve solo error, o llama explícitamente a s.Respond(ctx, resp).
func (r *Room) Message(ctx context.Context, s *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

// Manejadores con carga útil sin procesar: reciben directamente los bytes de la red (devolviendo ([]byte, error) o error).
func (r *Room) Ping(ctx context.Context, s *session.Session, raw []byte) ([]byte, error) {
	return raw, nil
}
```

De forma predeterminada, Nano utiliza Protocol Buffers (`codec.Protobuf()`). Pasa `nano.WithCodec(codec.JSON())` para usar JSON, o proporciona cualquier `codec.Codec` personalizado.

### Ruta

Una **ruta** identifica un manejador o un evento push:

- **Rutas de cliente a servidor**: utilizan el formato `<Servicio>.<Manejador>` (por ejemplo, `room.message` o `Room.Message`). Puedes personalizar los nombres mediante `component.WithName` y `component.WithNameFunc`.
- **Rutas de servidor a cliente**: identifican eventos push procesados por los clientes (por ejemplo, `onMessage`, `onNewUser`).

### Sesión

Un valor `*session.Session` representa una conexión activa de un cliente y proporciona:

- Un ID Snowflake único globalmente (`s.ID()`) y vinculación opcional de usuario (`s.Bind(uid)` / `s.UID()`, devolviendo `session.ErrInvalidUID` si `uid < 1`).
- Almacenamiento clave-valor por conexión seguro para concurrencia (`s.Set`, `s.Has`, `s.Delete`, `s.String`, `s.Int64`, `s.State`, `s.Restore`).
- Integración con el contexto de solicitud: `s.Context()` (cancelado automáticamente al ejecutar `Close()` / `Kick()`), `s.Respond(ctx, v)` (protegido contra respuestas duplicadas con `session.ErrReplyAlreadySent` y contextos Notify con `session.ErrNoRequestMID`), `session.MIDFromContext(ctx)`, `session.RouteFromContext(ctx)` y `session.FromContext(ctx)`.
- Mensajería hacia el cliente (`s.Push`, `s.Kick("reason")`) y llamadas a servicios transparentes a la ubicación (`s.Call(ctx, "Service.Method", req, &resp)`, `s.Notify("Service.Method", payload)`).
- Sincronización automática de sesiones modificadas en nodos Domain: `s.Bind`, `s.Set` y `s.Delete` marcan la sesión como modificada (*dirty*) para que el despachador del clúster invoque `s.SyncIfDirty()` automáticamente al finalizar el manejador (con `s.Sync()` explícito disponible cuando necesites sincronizar a mitad del manejador).
- Hooks globales de ciclo de vida (`session.Lifetime.OnClosed`, `session.Lifetime.OnBound`).

### Grupo

Un `*nano.Group` mantiene un conjunto nombrado de sesiones para distribuir mensajes de forma eficiente mediante `Broadcast` y `Multicast` filtrado (devolviendo `nano.ErrGroupClosed` si se opera sobre él tras llamar a `Close()`). Las cargas útiles se serializan una sola vez por llamada y se envían a todas las sesiones coincidentes. En modo clúster, los envíos dirigidos a sesiones alojadas en un mismo nodo Edge se agrupan automáticamente en una sola llamada RPC por lotes (`HandleBatchPush`).

### Tipos de mensaje

| Tipo | Dirección | Descripción |
| --- | --- | --- |
| **Request** | Cliente -> Servidor | Correlacionado mediante un ID de mensaje inmutable en `ctx`; devuelve `(*Resp, error)` / `([]byte, error)` o responde con `s.Respond(ctx, v)`. |
| **Response** | Servidor -> Cliente | Responde a una solicitud `Request` del cliente con el mismo ID de mensaje. |
| **Notify** | Cliente -> Servidor | Mensaje de disparo y olvido que no espera respuesta (`s.Respond` devuelve `session.ErrNoRequestMID`). |
| **Push** | Servidor -> Cliente | Evento iniciado por el servidor enviado con `s.Push`, `Group.Broadcast` o `Group.Multicast`. |

## Construcción de un servidor de chat

El siguiente ejemplo acepta clientes TCP puro y WebSocket en el mismo puerto `:3250` mediante `nano.WithHybridTransport()`, registra la latencia de los manejadores con `nano.WithMiddleware`, limpia desconexiones en el mismo carril con `component.SessionCloser` y devuelve errores estructurados mediante `nano.WithErrorHandler`:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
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
	r.timer = scheduler.Every(time.Minute, func() {
		log.Printf("active room members: %d", r.group.Count())
	})
}

func (r *Room) BeforeShutdown() {
	if r.timer != nil {
		r.timer.Stop()
	}
}

// OnSessionClosed implementa component.SessionCloser y se ejecuta en el propio carril de Room.
func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}

func (r *Room) Join(_ context.Context, s *session.Session, _ []byte) (*JoinResponse, error) {
	if err := s.Bind(s.ID()); err != nil {
		return nil, err
	}
	if err := s.Push("onMembers", &AllMembers{Members: r.group.Members()}); err != nil {
		return nil, err
	}
	if err := r.group.Broadcast("onNewUser", &NewUser{
		Content: fmt.Sprintf("User %d joined the room", s.UID()),
	}); err != nil {
		return nil, err
	}
	if err := r.group.Add(s); err != nil {
		return nil, err
	}
	return &JoinResponse{Result: "success"}, nil
}

func (r *Room) Message(_ context.Context, _ *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

func main() {
	reg := component.NewRegistry()
	reg.Register(
		NewRoom(),
		component.WithName("room"),
		component.WithNameFunc(strings.ToLower),
	)

	nano.Listen(":3250",
		nano.WithHybridTransport(),
		nano.WithWSPath("/nano"),
		nano.WithCheckOrigin(func(_ *http.Request) bool { return true }),
		nano.WithCodec(codec.JSON()),
		nano.WithRegistry(reg),
		nano.WithHealthAddr(":18080"),
		nano.WithMiddleware(func(next pipeline.HandlerFunc) pipeline.HandlerFunc {
			return func(ctx context.Context, s *session.Session, msg *pipeline.Message) error {
				start := time.Now()
				err := next(ctx, s, msg)
				log.Printf("route=%s sid=%d duration=%s err=%v", msg.Route, s.ID(), time.Since(start), err)
				return err
			}
		}),
		nano.WithErrorHandler(func(ctx context.Context, s *session.Session, _ string, err error) {
			if _, ok := session.MIDFromContext(ctx); ok {
				_ = s.Respond(ctx, &ErrorResponse{Error: err.Error()})
			}
		}),
	)
}
```

## Cómo probar tu servidor

### Pruebas unitarias de manejadores con `nanotest`

Prueba manejadores de componentes directamente sin abrir sockets de red utilizando `nanotest.NewSession()` y `nanotest.NewRequestContext(...)`:

```go
func TestRoomJoin(t *testing.T) {
	room := NewRoom()
	s, entity := nanotest.NewSession()
	ctx := nanotest.NewRequestContext(s, 1, "room.join", nil)

	resp, err := room.Join(ctx, s, nil)
	if err != nil {
		t.Fatalf("Join failed: %v", err)
	}
	if resp.Result != "success" || entity.FindResponseByRoute("onMembers") == nil {
		t.Fatalf("unexpected join result: %+v", resp)
	}
}
```

### Cliente en vivo y diagnósticos

Puedes conectarte a este servidor desde cualquier SDK oficial de Nano—[Go](https://github.com/nano-ecosystem/nano-client-go), [TypeScript/JavaScript](https://github.com/nano-ecosystem/nano-client-ts), [Python](https://github.com/nano-ecosystem/nano-client-python), [C#/.NET y Unity](https://github.com/nano-ecosystem/nano-client-csharp) o [Rust](https://github.com/nano-ecosystem/nano-client-rust)—para pruebas de integración, bots o clientes de juegos. Por ejemplo, en Go (`go get github.com/nano-ecosystem/nano-client-go`):

```go
ctx := context.Background()
c, err := nanoclient.DialWS(ctx, "ws://127.0.0.1:3250/nano")
// o sobre TCP puro en exactamente el mismo puerto:
// c, err := nanoclient.DialTCP(ctx, "127.0.0.1:3250")
```

Verifica el diagnóstico en tiempo de ejecución en cualquier momento a través del servidor de salud configurado con `nano.WithHealthAddr(":18080")`:

```bash
curl http://127.0.0.1:18080/healthz
curl http://127.0.0.1:18080/readyz
curl http://127.0.0.1:18080/stats
```

## Próximos pasos

- Lee [Nano CLI](./cli.md) para crear proyectos Unified o clústeres multinodo y ejecutarlos localmente con `nano dev` y `nano stats`.
- Lee [Patrones de diseño](./design_patterns.md) para dominar la planificación en 4 niveles de Nano, `scheduler.Async`/`Result`, `scheduler.Actor`, `SessionCloser` y `s.Call` transparente a la ubicación.
- Lee [Protocolo de comunicación](./communication_protocol.md) y [Compresión de rutas](./route_compression.md) para comprender el formato binario de paquetes.
- Lee [Clúster distribuido](./clustering.md) para escalar mediante nodos Unified, Seed, Edge y Domain.
