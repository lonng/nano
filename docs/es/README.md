# Nano

[![Release][release-badge]][release-url]
[![Go Version][goversion-badge]][goversion-url]
[![Go Reference][pkg-badge]][pkg-url]
[![Website][site-badge]][site-url]
[![Agent Skills][skills-badge]][skills-url]
[![License: MIT][license-badge]][license-url]

[![Go CI][ci-badge]][ci-url]
[![E2E Unified][e2e-unified-badge]][e2e-unified-url]
[![E2E Cluster][e2e-cluster-badge]][e2e-cluster-url]
[![E2E Resilience][e2e-resilience-badge]][e2e-resilience-url]
[![Coverage][coverage-badge]][coverage-url]
[![OpenSSF Scorecard][scorecard-badge]][scorecard-url]
[![Discord][discord-badge]][discord-url]

[English](../../README.md) | [简体中文](../zh-CN/README.md) | [繁體中文](../zh-TW/README.md) | [日本語](../ja/README.md) | [한국어](../ko/README.md) | **Español**

[release-badge]: https://img.shields.io/github/v/release/nano-ecosystem/nano?sort=semver
[release-url]: https://github.com/nano-ecosystem/nano/releases/latest
[goversion-badge]: https://img.shields.io/github/go-mod/go-version/nano-ecosystem/nano
[goversion-url]: ../../go.mod
[pkg-badge]: https://pkg.go.dev/badge/github.com/nano-ecosystem/nano.svg
[pkg-url]: https://pkg.go.dev/github.com/nano-ecosystem/nano
[site-badge]: https://img.shields.io/badge/docs-nanogg.dev-0d9488.svg
[site-url]: https://nanogg.dev
[skills-badge]: https://img.shields.io/badge/AI-Agent_Skills-0d9488.svg
[skills-url]: https://nanogg.dev/skills.json
[license-badge]: https://img.shields.io/badge/license-MIT-blue.svg
[license-url]: ../../LICENSE
[ci-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml/badge.svg?branch=main
[ci-url]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml
[e2e-unified-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-unified.yml/badge.svg?branch=main
[e2e-unified-url]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-unified.yml
[e2e-cluster-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-cluster.yml/badge.svg?branch=main
[e2e-cluster-url]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-cluster.yml
[e2e-resilience-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-resilience.yml/badge.svg?branch=main
[e2e-resilience-url]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-resilience.yml
[coverage-badge]: https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/nano-ecosystem/nano/badges/coverage.json
[coverage-url]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml
[scorecard-badge]: https://api.scorecard.dev/projects/github.com/nano-ecosystem/nano/badge
[scorecard-url]: https://scorecard.dev/viewer/?uri=github.com/nano-ecosystem/nano
[discord-badge]: https://img.shields.io/badge/Discord-community-5865F2.svg?logo=discord&logoColor=white
[discord-url]: https://discord.gg/eHEDrBH5PV

Nano es un framework de red ligero y de alto rendimiento para servidores de videojuegos en Go. Combina una CLI oficial para desarrolladores (`nano`), un modelo limpio basado en componentes, un entramado binario compacto en red, concurrencia vinculada a componentes diseñada para el éxito (*pit-of-success*) y soporte integrado para clústeres gRPC, para que puedas pasar de cero a un servidor de videojuegos en ejecución —de un solo proceso o multinodo— en cuestión de segundos.

La documentación completa está disponible en línea en **[nanogg.dev](https://nanogg.dev)** y en [`docs/es/`](./get_started.md) en seis idiomas.

Únete a la comunidad en [Discord](https://discord.gg/eHEDrBH5PV) o [Reddit](https://www.reddit.com/r/nanolabs/).

## Requisitos

- Go 1.26 o superior

## Inicio rápido con la CLI de `nano`

### 1. Instala la CLI de `nano`

Instálala con Go:

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
```

O descarga un binario precompilado para macOS, Linux o Windows desde [GitHub Releases](https://github.com/nano-ecosystem/nano/releases). Verifica tu entorno con:

```bash
nano doctor
```

### 2. Inicializa un proyecto desde una plantilla

Genera un proyecto listo para ejecutarse con `nano.yaml`, componentes iniciales y pruebas unitarias:

```bash
# Servidor Unified de un solo proceso (predeterminado: TCP + WebSocket en un mismo puerto)
nano init mygame

# O una topología de clúster distribuido Seed + Edge + Domain
nano init mygame -t cluster -m github.com/acme/mygame

# O un servidor interactivo de chat WebSocket con interfaz de navegador
nano init mygame -t ws-chat
```

### 3. Comienza a desarrollar con `nano dev`

```bash
cd mygame
go mod tidy
nano dev
```

`nano dev` lee `nano.yaml`, inicia cada nodo en orden de dependencia (`seed` → `domain` → `edge` / `unified`), inyecta `NANO_SEED_ADDR`, espera a que las sondas de salud `/readyz` respondan correctamente y recompila y reinicia los nodos automáticamente cuando editas archivos `.go`.

### 4. Haz crecer e inspecciona tu topología

```bash
# Genera un nuevo componente + prueba unitaria con nanotest
nano add component Match

# Agrega un nuevo nodo Domain y regístralo en nano.yaml
nano add node match -r domain

# Inspecciona /healthz, /readyz, roles y /stats en vivo en todos los nodos
nano stats --watch
```

Consulta la [guía de Nano CLI](./cli.md) para ver todos los comandos (`init`, `add`, `dev`, `stats`, `proto`, `template`, `doctor`, `completion`).

> **¿Usas Nano directamente como biblioteca de Go?** Agrégalo a un módulo existente con `go get github.com/nano-ecosystem/nano`.

## Escritura de componentes

Una vez que `nano init` genera la estructura de tu servidor, puedes concentrarte únicamente en la lógica de tus componentes. Los manejadores usan una firma canónica de Go de 3 argumentos: devolver `(*Resp, error)` responde automáticamente usando el ID de mensaje de solicitud inmutable transportado en `ctx`, y `OnSessionClosed` se ejecuta en el propio carril del planificador del componente sin necesidad de bloqueos:

```go
type Room struct {
	component.Base
	group *nano.Group
}

func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}

func (r *Room) Join(_ context.Context, s *session.Session, _ []byte) (*JoinResp, error) {
	if err := s.Bind(s.ID()); err != nil {
		return nil, err
	}
	if err := r.group.Add(s); err != nil {
		return nil, err
	}
	return &JoinResp{Members: r.group.Count()}, nil
}
```

### E/S asíncrona y llamadas transparentes a la ubicación

Mantén las operaciones de E/S bloqueantes (consultas a bases de datos, llamadas HTTP externas) fuera de los carriles serie mediante `scheduler.Async`: `.Then(...)` reanuda la ejecución en el **mismo carril exacto del planificador de origen** sin mutex manuales ni seguimiento manual de MID. Invoca otro componente mediante `s.Call(ctx, "Service.Method", req, &resp)`: se despacha localmente en el mismo carril en modo Unified o de forma transparente sobre gRPC en un clúster distribuido:

```go
func (m *PlayerManager) Login(ctx context.Context, s *session.Session, req *LoginReq) error {
	scheduler.Async(ctx, func(ctx context.Context) (*Player, error) {
		return db.QueryPlayer(ctx, req.PlayerID)
	}).Then(func(player *Player, err error) error {
		if err != nil {
			return err // se enruta automáticamente a nano.WithErrorHandler en este carril
		}
		m.players[player.ID] = player
		return s.Respond(ctx, &LoginResp{Player: player})
	})
	return nil
}
```

## Características principales

- **Flujo de desarrollo centrado en la CLI (`nano`)**: Impulsada por Cobra (`spf13/cobra`) con autocompletado de shell; crea proyectos Unified o en clúster (`nano init`), genera componentes y nodos (`nano add`), orquesta topologías locales multinodo con control de disponibilidad `/readyz` y recarga en caliente (`nano dev`), e inspecciona `/stats` en vivo (`nano stats`).
- **Arquitectura basada en componentes**: Agrupa manejadores en componentes reutilizables con hooks de ciclo de vida (`Init`, `AfterInit`, `BeforeShutdown`, `Shutdown`), limpieza de desconexión en el mismo carril (`component.SessionCloser`), middlewares envolventes conscientes del contexto (`WithMiddleware`), gestión unificada de errores (`WithErrorHandler`) y descubrimiento automático de rutas por reflexión con firma canónica de 3 argumentos.
- **Concurrencia diseñada para el éxito y planificación en 4 niveles**: Ejecuta manejadores secuencialmente en una única goroutine principal de lógica reiniciable (`scheduler.Global()`) de forma predeterminada —eliminando la contención de bloqueos en la lógica del juego—, o escala componentes mediante carriles dedicados (`component.WithDedicatedScheduler()`), carriles serie por clave (`component.WithKeyedScheduler`, `WithUIDScheduler`, `WithSessionScheduler`) o concurrencia sin estado (`component.WithConcurrent()`), respaldados por `scheduler.Async`/`Result`, `scheduler.KeyedQueue[K]` y `scheduler.Actor[K, S]`.
- **Transportes flexibles y gobernanza**: Soporte nativo para TCP puro (sin cifrar y con TLS mediante `WithTLS`), WebSocket (`WithWebSocket`), multiplexación TCP+WebSocket en un solo puerto (`WithHybridTransport`), transporte `cluster.Transport` intercambiable (para KCP/QUIC), límites de conexiones (`WithMaxConnections`), tiempos de espera de handshake y filtrado de IP.
- **Unified Node Architecture y clúster integrado**: Ejecuta todos los roles dentro de un único proceso **Unified** sin sobrecarga RPC, o escala horizontalmente a través de nodos **Seed** (o `cluster.Discovery` intercambiable), **Edge** y **Domain** sobre gRPC —con `s.Call` transparente a la ubicación, `s.Notify` de disparo y olvido, sincronización automática de sesiones modificadas (`s.SyncIfDirty` / `s.Sync`), enrutamiento persistente de sesiones, envíos masivos por lotes entre nodos Edge y expulsión iniciada por el servidor con `s.Kick`.
- **Códecs, pipelines y observabilidad intercambiables**: Incluye Protocol Buffers (`codec.Protobuf()`, predeterminado) y JSON (`codec.JSON()`) mediante `nano.WithCodec`, compresión de diccionario de rutas con control de versiones, grupos de sesiones para difusión multicast/broadcast agrupada, pipelines de entrada y salida conscientes del contexto, hooks de métricas (`WithMetrics`) y sondas `/healthz` / `/readyz` / `/stats` (`WithHealthAddr`).

## Visión general de la arquitectura

Nano separa con claridad el entramado de transporte, los pipelines de mensajes, la planificación vinculada a componentes y el enrutamiento opcional del clúster sobre gRPC:

![Arquitectura de Nano](../../media/architecture.svg)

Un servidor Nano está compuesto por uno o más [componentes](./get_started.md#componente). Cada componente expone métodos manejadores accesibles mediante rutas `<Componente>.<Manejador>`. Cuando un cliente envía una solicitud o notificación, Nano decodifica el paquete, ejecuta los hooks del pipeline de entrada, deserializa la carga útil mediante el `codec.Codec` configurado y despacha la llamada al carril del planificador del componente de destino o la reenvía por gRPC a un nodo Domain remoto.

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

| Lenguaje / Entorno | Repositorio | Transportes | Estado |
| --- | --- | --- | --- |
| **Go** | [nano-client-go](https://github.com/nano-ecosystem/nano-client-go) | TCP, TLS 1.2+, WS/WSS | [![CI](https://github.com/nano-ecosystem/nano-client-go/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-go/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-go?sort=semver)](https://github.com/nano-ecosystem/nano-client-go/releases/latest) |
| **TypeScript / JavaScript** (Navegador, Node.js, Bun, Cocos, WeChat) | [nano-client-ts](https://github.com/nano-ecosystem/nano-client-ts) | WebSocket / WSS | [![CI](https://github.com/nano-ecosystem/nano-client-ts/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-ts/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-ts?sort=semver)](https://github.com/nano-ecosystem/nano-client-ts/releases/latest) |
| **Python** (`asyncio`, 3.10+, sin dependencias) | [nano-client-python](https://github.com/nano-ecosystem/nano-client-python) | TCP, TLS, WebSocket | [![CI](https://github.com/nano-ecosystem/nano-client-python/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-python/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-python?sort=semver)](https://github.com/nano-ecosystem/nano-client-python/releases/latest) |
| **C# / .NET y Unity** (UPM) | [nano-client-csharp](https://github.com/nano-ecosystem/nano-client-csharp) | TCP, TLS, WebSocket | [![CI](https://github.com/nano-ecosystem/nano-client-csharp/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-csharp/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-csharp?sort=semver)](https://github.com/nano-ecosystem/nano-client-csharp/releases/latest) |
| **Rust** (`tokio` asíncrono) | [nano-client-rust](https://github.com/nano-ecosystem/nano-client-rust) | TCP | [![CI](https://github.com/nano-ecosystem/nano-client-rust/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-rust/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-rust?sort=semver)](https://github.com/nano-ecosystem/nano-client-rust/releases/latest) |

SDKs JavaScript heredados: [nano-websocket-client](https://github.com/nano-ecosystem/nano-websocket-client), [nano-egret-client](https://github.com/nano-ecosystem/nano-egret-client).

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
# o el benchmark heredado de E/S de red:
make bench-io
```

## Soporte para IA y agentes

Nano está diseñado para ser amigable con agentes de IA tanto para desarrolladores de aplicaciones como para colaboradores del repositorio:

- **Instrucciones del repositorio**: [AGENTS.md](../../AGENTS.md) (importado por [CLAUDE.md](../../CLAUDE.md) y alineado con [.github/copilot-instructions.md](../../.github/copilot-instructions.md))
- **Agent Skills (`skills/`)**: Explora el [catálogo de skills](../../skills/README.md) o instálalas con `npx skills add nano-ecosystem/nano` (cubre desarrollo de apps y clústeres Nano, así como la creación de PRs, Issues, pruebas E2E y documentación en 6 idiomas)
- **Endpoints legibles por máquina**: [nanogg.dev/llms.txt](https://nanogg.dev/llms.txt), [nanogg.dev/agents.md](https://nanogg.dev/agents.md) y [nanogg.dev/skills.json](https://nanogg.dev/skills.json)

## Cómo contribuir

¡Las contribuciones son bienvenidas! Lee [CONTRIBUTING.md](../../CONTRIBUTING.md) antes de abrir un pull request.

## Licencia

Nano se distribuye bajo la [licencia MIT](../../LICENSE).
