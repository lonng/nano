# Nano

[![CI][ci-badge]][ci-url]
[![Go Reference][pkg-badge]][pkg-url]
[![Go Report Card][report-badge]][report-url]
[![Website][site-badge]][site-url]
[![License: MIT][license-badge]][license-url]

[English](../../README.md) | [简体中文](../zh-CN/README.md) | [繁體中文](../zh-TW/README.md) | [日本語](../ja/README.md) | [한국어](../ko/README.md) | **Español**

[ci-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml/badge.svg?branch=main
[ci-url]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml
[pkg-badge]: https://pkg.go.dev/badge/github.com/nano-ecosystem/nano.svg
[pkg-url]: https://pkg.go.dev/github.com/nano-ecosystem/nano
[report-badge]: https://goreportcard.com/badge/github.com/nano-ecosystem/nano
[report-url]: https://goreportcard.com/report/github.com/nano-ecosystem/nano
[site-badge]: https://img.shields.io/badge/docs-nanogg.dev-0d9488.svg
[site-url]: https://nanogg.dev
[license-badge]: https://img.shields.io/badge/license-MIT-blue.svg
[license-url]: ../../LICENSE

Nano es un framework de red ligero y de alto rendimiento para servidores de videojuegos en Go. Ofrece una arquitectura limpia basada en componentes, un protocolo binario compacto en red, concurrencia vinculada a componentes diseñada para el éxito (*pit-of-success*) y soporte integrado para clústeres distribuidos con gRPC, para que puedas centrarte en la jugabilidad y la lógica de aplicación en lugar de escribir código repetitivo de red.

La documentación completa está disponible en línea en **[nanogg.dev](https://nanogg.dev)** y en [`docs/es/`](./get_started.md) en seis idiomas.

Nano es ideal para videojuegos multijugador en tiempo real, juegos sociales, servidores de juegos móviles y servicios WebSocket interactivos de cualquier escala.

Únete a la comunidad en [Discord](https://discord.gg/eHEDrBH5PV) o [Reddit](https://www.reddit.com/r/nanolabs/).

## Características principales

- **Arquitectura basada en componentes**: Agrupa manejadores en componentes reutilizables con hooks de ciclo de vida (`Init`, `AfterInit`, `BeforeShutdown`, `Shutdown`), limpieza de desconexión en el mismo carril (`component.SessionCloser`), middlewares envolventes conscientes del contexto (`WithMiddleware`), gestión unificada de errores (`WithErrorHandler`) y descubrimiento automático de rutas por reflexión con firma canónica de 3 argumentos.
- **Concurrencia diseñada para el éxito y planificación en 4 niveles**: Ejecuta manejadores secuencialmente en una única goroutine principal de lógica reiniciable (`scheduler.Global()`) de forma predeterminada —eliminando la contención de bloqueos en la lógica del juego—, o escala componentes mediante carriles dedicados (`component.WithDedicatedScheduler()`), carriles serie por clave (`component.WithKeyedScheduler`, `WithUIDScheduler`, `WithSessionScheduler`) o concurrencia sin estado (`component.WithConcurrent()`), respaldados por `scheduler.Async`/`Result`, `scheduler.KeyedQueue[K]` y `scheduler.Actor[K, S]`.
- **Transportes flexibles y gobernanza**: Soporte nativo para TCP puro (sin cifrar y con TLS mediante `WithTLS`), WebSocket (`WithWebSocket`), multiplexación TCP+WebSocket en un solo puerto (`WithHybridTransport`), transporte `cluster.Transport` intercambiable (para KCP/QUIC), límites de conexiones (`WithMaxConnections`), tiempos de espera de handshake y filtrado de IP.
- **Unified Node Architecture y clúster integrado**: Ejecuta todos los roles dentro de un único proceso **Unified** sin sobrecarga RPC, o escala horizontalmente a través de nodos **Seed** (o `cluster.Discovery` intercambiable), **Edge** y **Domain** sobre gRPC —con `s.Call` transparente a la ubicación, `s.Notify` de disparo y olvido, sincronización automática de sesiones modificadas (`s.SyncIfDirty` / `s.Sync`), enrutamiento persistente de sesiones, envíos masivos por lotes entre nodos Edge y expulsión iniciada por el servidor con `s.Kick`.
- **CLI oficial (`nano`)**: Basada en Cobra (`spf13/cobra`) con autocompletado de shell; crea proyectos Unified o en clúster (`nano init`), genera componentes y nodos (`nano add`), ejecuta topologías locales multinodo con control de disponibilidad `/readyz` y recarga en caliente (`nano dev`), e inspecciona `/stats` en vivo (`nano stats`).
- **Códecs, pipelines y observabilidad intercambiables**: Incluye Protocol Buffers (`codec.Protobuf()`, predeterminado) y JSON (`codec.JSON()`) mediante `nano.WithCodec`, compresión de diccionario de rutas con control de versiones, grupos de sesiones para difusión multicast/broadcast agrupada, pipelines de entrada y salida conscientes del contexto, hooks de métricas (`WithMetrics`) y sondas `/healthz` / `/readyz` / `/stats` (`WithHealthAddr`).

## Visión general de la arquitectura

Nano separa con claridad el entramado de transporte, los pipelines de mensajes, la planificación vinculada a componentes y el enrutamiento opcional del clúster sobre gRPC:

![Arquitectura de Nano](../../media/architecture.svg)

Un servidor Nano está compuesto por uno o más [componentes](./get_started.md#componente). Cada componente expone métodos manejadores accesibles mediante rutas `<Componente>.<Manejador>`. Cuando un cliente envía una solicitud o notificación, Nano decodifica el paquete, ejecuta los hooks del pipeline de entrada, deserializa la carga útil mediante el `codec.Codec` configurado y despacha la llamada al carril del planificador del componente de destino o la reenvía por gRPC a un nodo Domain remoto.

Los manejadores utilizan una firma canónica de Go de 3 argumentos:

- `ctx context.Context`: transporta la `*session.Session`, el ID de mensaje de solicitud inmutable (`session.MIDFromContext`), la ruta (`session.RouteFromContext`) y el `scheduler.Scheduler` activo, y se cancela automáticamente cuando se cierra la sesión.
- `s *session.Session`: representa al cliente conectado y almacena estado por conexión seguro para concurrencia.
- `req *PayloadType` o `raw []byte`: la carga útil deserializada de la solicitud o los bytes sin procesar recibidos de la red.

Devuelve `(*Resp, error)` desde un manejador para responder automáticamente usando el ID de mensaje inmutable en `ctx`, o responde explícitamente con `s.Respond(ctx, payload)`. Envía eventos iniciados por el servidor con `s.Push("eventName", payload)`, invoca servicios locales o remotos de forma transparente con `s.Call(ctx, "Service.Method", req, &resp)` o `s.Notify("Service.Method", payload)`, o desconecta de forma ordenada con `s.Kick("reason")`.

## Requisitos

- Go 1.26 o superior

## Instalación

Instala la biblioteca de Go:

```bash
go get github.com/nano-ecosystem/nano
```

De forma opcional, instala la CLI oficial `nano` para inicializar proyectos, orquestar clústeres locales multinodo (`nano dev`) e inspeccionar `/stats` en vivo (`nano stats`):

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano init --template cluster --module github.com/acme/mygame mygame
cd mygame && go mod tidy && nano dev
```

Consulta la [guía de Nano CLI](./cli.md) para ver todos los comandos (`init`, `add`, `dev`, `stats`, `proto`, `template`, `doctor`).

## Inicio rápido

```go
package main

import (
	"context"
	"net/http"
	"strings"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/session"
)

type (
	Room struct {
		component.Base
		group *nano.Group
	}

	UserMessage struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}

	JoinResponse struct {
		Code   int    `json:"code"`
		Result string `json:"result"`
	}
)

func NewRoom() *Room {
	return &Room{group: nano.NewGroup("room")}
}

// OnSessionClosed se ejecuta en el propio carril del planificador de Room cuando un cliente se desconecta.
func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}

func (r *Room) Join(_ context.Context, s *session.Session, _ []byte) (*JoinResponse, error) {
	if err := s.Bind(s.ID()); err != nil {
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
	nano.Listen(":3250",
		nano.WithWebSocket(),
		nano.WithWSPath("/nano"),
		nano.WithCheckOrigin(func(_ *http.Request) bool { return true }),
		nano.WithCodec(codec.JSON()),
		nano.WithComponent(
			NewRoom(),
			component.WithName("room"),
			component.WithNameFunc(strings.ToLower),
		),
	)
}
```

### Gestión de trabajo asíncrono

Mantén las operaciones de E/S bloqueantes (como consultas a bases de datos o llamadas HTTP externas) fuera de los carriles serie del planificador. Lanza trabajo asíncrono con `scheduler.Async` y reanuda la ejecución en el **mismo carril exacto del planificador de origen** con `.Then(...)` —sin goroutines manuales, mutex ni gestión manual de MID:

```go
func (m *PlayerManager) Login(ctx context.Context, s *session.Session, req *LoginRequest) error {
	scheduler.Async(ctx, func(ctx context.Context) (*Player, error) {
		return db.QueryPlayer(ctx, req.PlayerID)
	}).Then(func(player *Player, err error) error {
		if err != nil {
			return err // se enruta automáticamente a nano.WithErrorHandler en este carril
		}
		m.players[player.ID] = player
		return s.Respond(ctx, &LoginResponse{Player: player})
	})
	return nil
}
```

### Clúster distribuido

Nano implementa la **Unified Node Architecture** (`Unified`, `Seed`, `Edge`, `Domain`). Comienza con un único proceso **Unified** y escala horizontalmente separando nodos de entrada **Edge** con estado y nodos de servicio **Domain** sobre gRPC sin reescribir los manejadores de componentes: `s.Call` despacha localmente en el carril o de forma remota sobre gRPC con total transparencia, y las mutaciones de sesión se sincronizan automáticamente de vuelta al nodo Edge al finalizar.

Consulta el [ejemplo de chat en clúster distribuido](../../examples/cluster) y el [ejemplo de enrutamiento remoto personalizado](../../examples/customroute) para ver configuraciones completas y ejecutables.

## Estructura de paquetes

| Paquete | Responsabilidad |
| --- | --- |
| `nano` | Puntos de entrada del servidor (`Listen`, `Shutdown`), opciones funcionales (`Option`), `Logger` y grupos de sesiones (`Group`) |
| `cluster` | Ciclo de vida de `Node` en clúster, manejadores TCP/WebSocket/Híbrido, membresía gRPC y pools de conexiones |
| `component` | Ciclo de vida de componentes (`Base`, `SessionCloser`), `Registry`, opciones de planificador en 4 niveles y descubrimiento de manejadores |
| `session` | Estado de sesión de cliente, vinculación de UID, contextos de solicitud inmutables, sincronización automática de sesiones modificadas, `Connections` Snowflake, enrutador persistente y hooks de cierre |
| `scheduler` | Planificador global reiniciable (`Run`, `Post`), temporizadores (`Every`, `After`, `Repeat`, `ScheduleCondition`), `Lane`, `KeyedQueue[K]`, `Actor[K, S]` y `Async`/`Result` |
| `pipeline` | Interceptores de entrada y salida componibles conscientes del contexto (`HandlerFunc`) y `Middleware` envolventes |
| `codec` | Interfaz intercambiable `Codec` con implementaciones integradas `Protobuf()` (predeterminada) y `JSON()` |
| `nanotest` | Doble de pruebas `NetworkEntity` en memoria seguro para concurrencia, `NewSession` y `NewRequestContext` para pruebas unitarias de manejadores |
| `cmd/nano` | CLI oficial `nano` basada en Cobra (`init`, `add`, `dev`, `stats`, `proto`, `template`, `doctor`, `completion`) |

## Documentación

Explora el sitio de documentación interactiva en **[nanogg.dev](https://nanogg.dev)** o lee directamente en el repositorio:

| Guía | Tema |
| --- | --- |
| [Primeros pasos](./get_started.md) | Conceptos básicos, manejadores de 3 argumentos, componentes, sesiones, grupos y servidor de chat paso a paso |
| [Nano CLI](./cli.md) | Generación de proyectos (`init`), generadores (`add`), orquestador local de clústeres (`dev`), `stats` y `doctor` |
| [Patrones de diseño](./design_patterns.md) | Concurrencia diseñada para el éxito, planificación en 4 niveles, `Async`/`Result`, `Actor`, `SessionCloser` y `s.Call` transparente a la ubicación |
| [Protocolo de comunicación](./communication_protocol.md) | Entramado de paquetes, negociación de handshake (`user`, `500`/`501`, `dictVersion`), heartbeats y `Kick` |
| [Compresión de rutas](./route_compression.md) | Códigos de ruta de diccionario de 2 bytes y caché de reconexión `dictVersion` con SHA-256 |
| [Clúster distribuido](./clustering.md) | Unified Node Architecture (`Unified`/`Seed`/`Edge`/`Domain`), sincronización automática de sesiones modificadas, `Session.Call`, particionamiento personalizado, envío por lotes y `Discovery` |
| [Transportes y seguridad](./transports_and_security.md) | TCP, TCP TLS 1.2+ nativo, WS/WSS, híbrido TCP+WS, `Transport` personalizado, gobernanza y `SingleSession` |
| [Observabilidad y operaciones](./observability_and_operations.md) | `MetricsHooks`, `/healthz`/`/readyz`/`/stats`, despliegue en Kubernetes, cierre ordenado y pruebas E2E |
| [Referencia de configuración](./configuration_reference.md) | Referencia completa de cada `nano.Option`, `component.Option` y las APIs de `session`, `scheduler`, `codec`, `pipeline` y `nanotest` |
| [Referencia de API (pkg.go.dev)](https://pkg.go.dev/github.com/nano-ecosystem/nano) | Documentación generada de los paquetes de Go |

## SDKs de cliente y ejemplos

### SDKs de cliente

- **JavaScript**: [nano-websocket-client](https://github.com/nano-ecosystem/nano-websocket-client), [nano-egret-client](https://github.com/nano-ecosystem/nano-egret-client)
- **TypeScript / Cocos Creator**: [nano-client-ts](https://github.com/adoontheway/nano-client-ts)

### Ecosistema y plugins de terceros

Los plugins oficiales de terceros, integraciones externas (proveedores de `cluster.Discovery` para etcd/Consul/NATS/Kubernetes, adaptadores personalizados de `cluster.Transport` como KCP/QUIC, exportadores de `cluster.Metrics` para Prometheus/OpenTelemetry y códecs personalizados) y SDKs de cliente se mantienen en la organización **[Nano Ecosystem](https://github.com/nano-ecosystem)** para que el núcleo `github.com/nano-ecosystem/nano` siga siendo ligero y con dependencias mínimas.

### Ejemplos

- [Sala de chat WebSocket](../../examples/demo/chat) — un servidor de chat completo en ~100 líneas de Go
- [Demo Tadpole](../../examples/demo/tadpole) — demo multijugador en tiempo real para navegador
- [Chat en clúster distribuido](../../examples/cluster) — servicios multinodo Seed, Edge y de dominio Chat
- [Enrutamiento remoto personalizado](../../examples/customroute) — selección personalizada de fragmentos (shards) de nodos Domain
- [Nano Mahjong Server](https://github.com/nano-ecosystem/nanoserver) — servidor completo de juego multijugador en producción

## Desarrollo

### Ejecución de pruebas

```bash
make test
# o directamente:
go test -v -race -count=1 ./...
```

### Pruebas de extremo a extremo (E2E) en contenedores

Nano incluye una suite E2E contenerizada con múltiples topologías en [`tests/e2e`](../../tests/e2e/README.md) que cubre transportes Unified TCP/TLS/híbrido, clústeres multinodo con sharding, `examples/cluster`, pruebas de caos con inyección de fallos en contenedores y pruebas de estrés de concurrencia:

```bash
make e2e-unified-tcp-tls
make e2e-cluster-sharded
make e2e-chaos
# o ejecutar todas las topologías secuencialmente:
make e2e
```

### Análisis estático y formato

```bash
make vet
make lint
```

### Regeneración de Protocol Buffers

Instala el compilador de Protocol Buffers y los complementos para Go:

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
```

Después regenera las definiciones gRPC del clúster con:

```bash
make proto
```

### Benchmarks

```bash
make bench
# o directamente:
go test -v -tags benchmark ./benchmark/io
```

## Soporte para AI y Agentes

Nano está diseñado para ser amigable con agentes de IA tanto para desarrolladores de aplicaciones como para colaboradores del repositorio:

- **Instrucciones del repositorio**: [AGENTS.md](../../AGENTS.md) (importado por [CLAUDE.md](../../CLAUDE.md) y alineado con [.github/copilot-instructions.md](../../.github/copilot-instructions.md))
- **Agent Skills (`skills/`)**: Explora el [catálogo de skills](../../skills/README.md) o instálalas con `npx skills add nano-ecosystem/nano` (cubre desarrollo de apps y clústeres Nano, así como la creación de PRs, Issues, pruebas E2E y documentación en 6 idiomas)
- **Endpoints legibles por máquina**: [nanogg.dev/llms.txt](https://nanogg.dev/llms.txt), [nanogg.dev/agents.md](https://nanogg.dev/agents.md) y [nanogg.dev/skills.json](https://nanogg.dev/skills.json)

## Cómo contribuir

¡Las contribuciones son bienvenidas! Lee [CONTRIBUTING.md](../../CONTRIBUTING.md) antes de abrir un pull request.

## Licencia

Nano se distribuye bajo la [licencia MIT](../../LICENSE).
