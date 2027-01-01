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

Nano es un framework de red ligero y de alto rendimiento para servidores de videojuegos en Go. Ofrece una arquitectura limpia basada en componentes, un protocolo binario compacto en red, planificación lógica en una sola goroutine y soporte integrado para clústeres distribuidos con gRPC, para que puedas centrarte en la jugabilidad y la lógica de aplicación en lugar de escribir código repetitivo de red.

La documentación completa está disponible en línea en **[nanogg.dev](https://nanogg.dev)** y en [`docs/es/`](./get_started.md) en seis idiomas.

Nano es ideal para videojuegos multijugador en tiempo real, juegos sociales, servidores de juegos móviles y servicios WebSocket interactivos de cualquier escala.

Únete a la comunidad en [Discord](https://discord.gg/eHEDrBH5PV) o [Reddit](https://www.reddit.com/r/nanolabs/).

## Características principales

- **Arquitectura basada en componentes**: Agrupa manejadores en componentes reutilizables con hooks de ciclo de vida (`Init`, `AfterInit`, `BeforeShutdown`, `Shutdown`), middlewares envolventes (`WithMiddleware`), gestión unificada de errores (`WithErrorHandler`) y descubrimiento automático de rutas por reflexión.
- **Planificación lógica secuencial**: De forma predeterminada, todos los manejadores y temporizadores se ejecutan secuencialmente en una única goroutine principal de lógica —eliminando la contención de bloqueos en la lógica del juego—, con enrutamiento opcional por componente mediante `scheduler.LocalScheduler` y `scheduler.KeyedQueue` para cargas concurrentes.
- **Transportes flexibles y gobernanza**: Soporte nativo para TCP puro (sin cifrar y con TLS), WebSocket (WS/WSS), multiplexación TCP+WebSocket en un solo puerto (`WithHybridTransport`), transporte `cluster.Transport` intercambiable (para KCP/QUIC), límites de conexiones (`WithMaxConnections`), tiempos de espera de handshake y filtrado de IP.
- **Unified Node Architecture y clúster integrado**: Ejecuta todos los roles dentro de un único proceso **Unified** sin sobrecarga RPC, o escala horizontalmente a través de nodos **Seed** (o `cluster.Discovery` intercambiable), **Edge** y **Domain** sobre gRPC —con enrutamiento persistente de sesiones, sincronización de sesión (`s.Sync`), RPC solicitud-respuesta en el ámbito de la sesión (`s.Call`), envíos masivos por lotes entre nodos Edge y expulsión iniciada por el servidor con `s.Kick`.
- **CLI oficial (`nano`)**: Basada en Cobra (`spf13/cobra`) con autocompletado de shell; crea proyectos Unified o en clúster (`nano init`), genera componentes y nodos (`nano add`), ejecuta topologías locales multinodo con control de disponibilidad `/readyz` y recarga en caliente (`nano dev`), e inspecciona `/stats` en vivo (`nano stats`).
- **Serialización, pipelines y observabilidad intercambiables**: Incluye serializadores para Protocol Buffers (predeterminado) y JSON, compresión de diccionario de rutas con control de versiones, grupos de sesiones para difusión multicast/broadcast agrupada, pipelines de entrada y salida, hooks de métricas (`WithMetrics`) y sondas `/healthz` / `/readyz` / `/stats` (`WithHealthAddr`).

## Visión general de la arquitectura

Nano separa con claridad el entramado de transporte, los pipelines de mensajes, la ejecución de componentes en una sola goroutine y el enrutamiento opcional del clúster sobre gRPC:

![Arquitectura de Nano](../../media/architecture.svg)

Un servidor Nano está compuesto por uno o más [componentes](./get_started.md#componente). Cada componente expone métodos manejadores accesibles mediante rutas `<Componente>.<Manejador>`. Cuando un cliente envía una solicitud o notificación, Nano decodifica el paquete, ejecuta los hooks del pipeline de entrada, deserializa la carga útil al tipo de argumento del manejador y despacha la llamada al planificador local o la reenvía por gRPC a un nodo Domain remoto:

- `*session.Session`: representa al cliente conectado y almacena el estado por conexión.
- `*PayloadType` o `[]byte`: la carga útil deserializada de la solicitud o los bytes sin procesar recibidos de la red.

Dentro de un manejador, puedes responder al cliente con `s.Response(payload)`, enviar eventos iniciados por el servidor con `s.Push("eventName", payload)`, invocar un servicio remoto en el ámbito de la sesión con `s.Call(ctx, "Service.Method", req, &resp)` o `s.RPC("Service.Method", payload)`, o desconectar de forma ordenada con `s.Kick("reason")`.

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
	"net/http"
	"strings"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/serialize/json"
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

func (r *Room) AfterInit() {
	session.Lifetime.OnClosed(func(s *session.Session) {
		_ = r.group.Leave(s)
	})
}

func (r *Room) Join(s *session.Session, _ []byte) error {
	if err := s.Bind(s.ID()); err != nil {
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
		nano.WithWebSocket(true),
		nano.WithWSPath("/nano"),
		nano.WithCheckOriginFunc(func(_ *http.Request) bool { return true }),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithComponents(components),
	)
}
```

### Gestión de trabajo asíncrono

Mantén las operaciones de E/S bloqueantes (como consultas a bases de datos o llamadas HTTP externas) fuera de la goroutine principal de lógica. Ejecuta las operaciones lentas en una goroutine independiente y devuelve las mutaciones de estado al planificador con `scheduler.PushTask`:

```go
func (m *PlayerManager) Login(s *session.Session, req *LoginRequest) error {
	go func() {
		player, err := db.QueryPlayer(req.PlayerID)
		scheduler.PushTask(func() {
			if err != nil {
				_ = s.Response(&LoginResponse{Error: err.Error()})
				return
			}
			m.players[player.ID] = player
			_ = s.Push("Player.LoginSuccess", &LoginResponse{Player: player})
		})
	}()
	return nil
}
```

### Clúster distribuido

Nano implementa la **Unified Node Architecture** (`Unified`, `Seed`, `Edge`, `Domain`). Comienza con un único proceso **Unified** y escala horizontalmente separando nodos de entrada **Edge** con estado y nodos de servicio **Domain** sobre gRPC sin reescribir los manejadores de componentes.

Consulta el [ejemplo de chat en clúster distribuido](../../examples/cluster) y el [ejemplo de enrutamiento remoto personalizado](../../examples/customerroute) para ver configuraciones completas y ejecutables.

## Estructura de paquetes

| Paquete | Responsabilidad |
| --- | --- |
| `nano` | Puntos de entrada del servidor (`Listen`, `Shutdown`), opciones funcionales (`Option`) y grupos de sesiones (`Group`) |
| `cluster` | Ciclo de vida de `Node` en clúster, manejadores TCP/WebSocket, membresía gRPC y pools de conexiones |
| `component` | Interfaces de ciclo de vida de componentes y descubrimiento de manejadores por reflexión |
| `session` | Estado de sesión de cliente, vinculación de UID, enrutador persistente de servicios y hooks de cierre |
| `scheduler` | Cola de tareas en una sola goroutine, temporizadores y punto de extensión `LocalScheduler` |
| `pipeline` | Interceptores componibles de mensajes entrantes y salientes |
| `serialize` | Interfaz intercambiable `Serializer` con implementaciones `protobuf` y `json` |
| `service` | Conteo de conexiones y generación distribuida de ID de sesión Snowflake |
| `mock` | Doble de pruebas `NetworkEntity` en memoria para pruebas unitarias de manejadores |
| `cmd/nano` | CLI oficial `nano` basada en Cobra (`init`, `add`, `dev`, `stats`, `proto`, `template`, `doctor`, `completion`) |

## Documentación

Explora el sitio de documentación interactiva en **[nanogg.dev](https://nanogg.dev)** o lee directamente en el repositorio:

| Guía | Tema |
| --- | --- |
| [Primeros pasos](./get_started.md) | Conceptos básicos, componentes, manejadores, sesiones, grupos y servidor de chat paso a paso |
| [Nano CLI](./cli.md) | Generación de proyectos (`init`), generadores (`add`), orquestador local de clústeres (`dev`), `stats` y `doctor` |
| [Patrones de diseño](./design_patterns.md) | Planificación en una sola goroutine, E/S asíncrona, `LocalScheduler`, `KeyedQueue`, middlewares y pipelines |
| [Protocolo de comunicación](./communication_protocol.md) | Entramado de paquetes, negociación de handshake (`user`, `500`/`501`, `dictVersion`), heartbeats y `Kick` |
| [Compresión de rutas](./route_compression.md) | Códigos de ruta de diccionario de 2 bytes y caché de reconexión `dictVersion` con SHA-256 |
| [Clúster distribuido](./clustering.md) | Unified Node Architecture (`Unified`/`Seed`/`Edge`/`Domain`), `Session.Sync`, `Session.Call`, particionamiento personalizado, envío por lotes y `Discovery` |
| [Transportes y seguridad](./transports_and_security.md) | TCP, TCP TLS 1.2+ nativo, WS/WSS, híbrido TCP+WS, `Transport` personalizado, gobernanza y `SingleSession` |
| [Observabilidad y operaciones](./observability_and_operations.md) | `MetricsHooks`, `/healthz`/`/readyz`/`/stats`, despliegue en Kubernetes, cierre ordenado y pruebas E2E |
| [Referencia de configuración](./configuration_reference.md) | Referencia completa de cada `nano.Option`, `component.Option` y las APIs de `session` y `scheduler` |
| [Referencia de API (pkg.go.dev)](https://pkg.go.dev/github.com/nano-ecosystem/nano) | Documentación generada de los paquetes de Go |

## SDKs de cliente y ejemplos

### SDKs de cliente

- **JavaScript**: [nano-websocket-client](https://github.com/nano-ecosystem/nano-websocket-client), [nano-egret-client](https://github.com/nano-ecosystem/nano-egret-client)
- **TypeScript / Cocos Creator**: [nano-client-ts](https://github.com/adoontheway/nano-client-ts)

### Ecosistema y plugins de terceros

Los plugins oficiales de terceros, integraciones externas (proveedores de `cluster.Discovery` para etcd/Consul/NATS/Kubernetes, adaptadores personalizados de `cluster.Transport` como KCP/QUIC, exportadores de `cluster.Metrics` para Prometheus/OpenTelemetry y serializadores adicionales) y SDKs de cliente se mantienen en la organización **[Nano Ecosystem](https://github.com/nano-ecosystem)** para que el núcleo `github.com/nano-ecosystem/nano` siga siendo ligero y con dependencias mínimas.

### Ejemplos

- [Sala de chat WebSocket](../../examples/demo/chat) — un servidor de chat completo en ~100 líneas de Go
- [Demo Tadpole](../../examples/demo/tadpole) — demo multijugador en tiempo real para navegador
- [Chat en clúster distribuido](../../examples/cluster) — servicios multinodo Seed, Edge y de dominio Chat
- [Enrutamiento remoto personalizado](../../examples/customerroute) — selección personalizada de fragmentos (shards) de nodos Domain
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
