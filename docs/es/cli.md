---
title: Nano CLI
description: "Inicializa proyectos Nano Unified o multinodo, genera componentes y nodos de clúster, orquesta topologías locales con recarga en caliente e inspecciona /stats en vivo con la CLI nano basada en Cobra."
group: start
order: 15
---

# Nano CLI (`nano`)

La herramienta oficial de línea de comandos **`nano`** se encuentra dentro de `github.com/nano-ecosystem/nano` (`cmd/nano`) y está construida sobre **[Cobra](https://github.com/spf13/cobra)** (`spf13/cobra`). Agiliza la creación inicial de proyectos, la generación de componentes y nodos de clúster (`unified`, `seed`, `edge`, `domain`), la compilación de archivos `.proto`, la ejecución local de topologías multinodo con recarga en caliente, la inspección en vivo de los endpoints `/healthz`, `/readyz` y `/stats`, y la generación de scripts de autocompletado de shell.

## Instalación

### Mediante `go install` (recomendado)

Requiere Go 1.26 o superior:

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano version
```

### Binarios precompilados

Cada versión etiquetada (`v0.11.0` y posteriores) publica archivos precompilados y sumas SHA-256 (`checksums.txt`) para `darwin`, `linux` y `windows` (`amd64` y `arm64`) en [GitHub Releases](https://github.com/nano-ecosystem/nano/releases).

En versiones con `provenance.sigstore.json`, verifica el archivo descargado **antes de extraerlo**. Sustituye la etiqueta y la plataforma del ejemplo. Si la verificación falla, detén la instalación. Las versiones 0.11 y 0.12 solo tienen sumas de comprobación: confirman la integridad, no el origen de la compilación.

```bash
tag=vX.Y.Z
gh attestation verify "nano_${tag}_linux_amd64.tar.gz" \
  -R nano-ecosystem/nano --bundle provenance.sigstore.json \
  --signer-workflow nano-ecosystem/nano/.github/workflows/release.yml \
  --source-ref "refs/tags/$tag"
```

### Desde el código fuente

```bash
git clone https://github.com/nano-ecosystem/nano.git
cd nano
make cli          # compila ./bin/nano
make cli-install  # instala en $GOBIN / $GOPATH/bin
```

## Comprobar un proyecto generado

Con Go 1.26 o posterior y la CLI instalada, ejecuta estos comandos en un directorio nuevo. Para revisar un cambio en la entrada a una sala, lee [nano-app-dev](https://nanogg.dev/skills/nano-app-dev.md) o comparte la guía con un asistente de IA. Añade una comprobación a `TestRoomJoinAndMessage` y repite las pruebas. El [índice de guías](https://nanogg.dev/llms.txt) sirve para desarrollar; Nano no aloja modelos ni implementa la IA del juego.

```bash
nano init arena --template unified -m example.com/arena
cd arena
go mod tidy
go test ./...
```

## Flujo de trabajo rápido

```bash
# 1. Verifica las herramientas locales de Go, protoc y Docker
nano doctor

# 2. Crea la estructura de un proyecto en clúster multinodo (Seed + Edge + dominio Room)
nano init --template cluster --module github.com/acme/mygame mygame
cd mygame
go mod tidy

# 3. Genera un nuevo componente y añade otro nodo domain o edge
nano add component inventory
nano add node --role domain chat
nano add node --role edge edge-2

# 4. Ejecuta toda la topología local con control de disponibilidad y recarga en caliente
nano dev

# 5. En otra terminal, inspecciona en vivo el estado de salud, los roles, las sesiones y la profundidad de cola
nano stats --watch 2s
```

> [!TIP]
> Construida sobre Cobra (`spf13/cobra`), `nano` admite flags cortos estilo POSIX (`-t`, `-m`, `-r`, `-f`, `-w`), flags en cualquier posición (`nano init mygame -t cluster -m github.com/acme/mygame`), `--help` por comando y autocompletado de shell mediante `nano completion bash|zsh|fish|powershell`.

## Referencia de comandos

| Comando | Propósito |
| --- | --- |
| `nano init [flags] <dir>` | Inicializa un nuevo proyecto Nano a partir de una plantilla integrada o personalizada |
| `nano template list` / `export` | Lista las plantillas integradas o exporta una para personalizarla localmente |
| `nano add component [flags] <Name>` | Genera un componente de Nano (`component.Base` + manejador de 3 argumentos + prueba unitaria con `nanotest`) |
| `nano add node [flags] <name>` | Añade un punto de entrada `seed`, `edge` o `domain` y actualiza `nano.yaml` |
| `nano dev [flags]` | Compila y ejecuta localmente la topología de `nano.yaml` con espera `/readyz` y recarga en caliente |
| `nano stats [flags] [addr...]` | Consulta `/healthz`, `/readyz` y `/stats` en todos los nodos de `nano.yaml` o en direcciones explícitas |
| `nano proto [flags]` | Compila definiciones `.proto` mediante `protoc` (`protoc-gen-go` y opcionalmente `protoc-gen-go-grpc`) |
| `nano doctor [--json]` | Comprueba la versión de Go, los complementos de `protoc`, Docker Compose y la validez de `nano.yaml` |
| `nano version [--json]` | Muestra la versión de la CLI, el entorno de ejecución de Go, la plataforma, el commit y la fecha de compilación |
| `nano completion <shell>` | Genera scripts de autocompletado para `bash`, `zsh`, `fish` o `powershell` |

---

## Creación inicial de proyectos (`nano init` y `nano template`)

Nano incluye tres plantillas integradas y verificadas en CI:

| Plantilla | Modo | Qué incluye |
| --- | --- | --- |
| `unified` (predeterminada) | `unified` | Nodo **Unified** de un solo proceso híbrido TCP + WebSocket con `nano.WithCodec`, `component.SessionCloser`, middleware de registro, manejador unificado de errores, `/healthz`/`/readyz`/`/stats`, `nano.yaml`, `AGENTS.md` y pruebas unitarias basadas en `nanotest` |
| `cluster` | `cluster` | Topología multinodo **Seed + Edge + dominio Room** con `node_id` único para cada nodo Edge, sincronización automática de sesiones modificadas, `component.SessionCloser`, `nano.yaml`, `Dockerfile`, `docker-compose.yml` y pruebas unitarias basadas en `nanotest` |
| `ws-chat` | `unified` | Nodo Unified minimalista de chat por WebSocket (`nano.WithComponent` + `codec.JSON()`) con un cliente de depuración integrado para navegador y pruebas con `nanotest` |

### Flags comunes

```bash
nano init --template unified --module github.com/acme/chat ./chat
nano init --template cluster --serializer protobuf ./rpg-cluster
nano init --template ws-chat --no-ai ./quick-demo
```

- `--template <name>`: Plantilla integrada (`unified`, `cluster`, `ws-chat`).
- `--module <path>`: Ruta del módulo de Go escrita en `go.mod` y `nano.yaml` (por defecto usa el nombre del directorio).
- `--serializer <json|protobuf>`: Códec de carga útil predeterminado configurado mediante `nano.WithCodec(codec.JSON())` o `nano.WithCodec(codec.Protobuf())` (`json` por defecto en proyectos generados).
- `--no-ai`: Omite la generación de un archivo `AGENTS.md` a nivel de proyecto.
- `--template-dir <path>`: Renderiza desde un directorio de plantilla local personalizado en lugar de una plantilla integrada.
- `--force`: Permite inicializar un proyecto dentro de un directorio no vacío.

### Personalización de plantillas

Exporta cualquier plantilla integrada para adaptarla a tu estudio o equipo:

```bash
nano template list
nano template export cluster ./my-studio-template
# Edita los archivos dentro de ./my-studio-template y luego crea proyectos a partir de ella:
nano init --template-dir ./my-studio-template --module github.com/acme/arena ./arena
```

---

## Manifiesto declarativo de topología (`nano.yaml`)

Cada proyecto creado con `nano init` incluye un archivo `nano.yaml` que describe sus nodos ejecutables, roles, dependencias, puertos e IDs Snowflake de los nodos Edge:

```yaml
name: mygame
module: github.com/acme/mygame
mode: cluster
serializer: json

nodes:
  - name: seed
    role: seed
    cmd: ./cmd/seed
    service_addr: 127.0.0.1:24560
    health_addr: 127.0.0.1:28080
  - name: room-1
    role: domain
    cmd: ./cmd/room
    depends_on: [seed]
    service_addr: 127.0.0.1:24562
    health_addr: 127.0.0.1:28082
  - name: edge-1
    role: edge
    cmd: ./cmd/edge
    depends_on: [seed, room-1]
    node_id: 1
    service_addr: 127.0.0.1:24561
    client_addr: 127.0.0.1:24590
    health_addr: 127.0.0.1:28081
```

`nano` valida `nano.yaml` automáticamente antes de iniciar o modificar topologías:
- Rechaza nombres de nodo duplicados, valores `node_id` de Edge duplicados y direcciones de escucha en conflicto (`service_addr`, `client_addr`, `health_addr`).
- Detecta ciclos o referencias desconocidas en `depends_on`.
- Calcula un orden topológico determinista de arranque (`seed` -> `domain` -> `edge`) y de cierre ordenado (`edge`/`unified` -> `domain` -> `seed`).

---

## Generación de componentes, nodos y Protobufs

### `nano add component`

Genera un componente listo para registrar que incrusta `component.Base` con manejadores canónicos de 3 argumentos, junto con una prueba unitaria basada en `nanotest` (`nanotest.NewSession` y `nanotest.NewRequestContext`):

```bash
nano add component MatchMaker
# Crea:
#   internal/service/match_maker.go
#   internal/service/match_maker_test.go
```

Flags opcionales: `--dir <path>` (`internal/service` por defecto), `--pkg <name>`, `--force`.

### `nano add node`

Genera `cmd/<name>/main.go` (configurado con `nano.WithCodec`, `nano.WithRegistry` y `nano.WithNodeID` para nodos Edge) y añade el nodo a `nano.yaml` con puertos sin conflictos, las dependencias `depends_on` adecuadas y un `node_id` Snowflake incrementado automáticamente para los nodos Edge:

```bash
nano add node --role domain chat
nano add node --role edge edge-2
```

Los roles válidos son `seed`, `edge` y `domain` (`domain` por defecto).

### `nano proto`

Descubre archivos `.proto` dentro de `--dir` (`proto` por defecto) y los compila con `protoc`:

```bash
nano proto --dir proto --out . --grpc
```

Ejecuta primero `nano doctor` si `protoc`, `protoc-gen-go` o `protoc-gen-go-grpc` no están disponibles en tu `PATH`.

---

## Orquestación local multinodo (`nano dev`)

`nano dev` compila y arranca todos los nodos definidos en `nano.yaml` en orden topológico:

```bash
nano dev
```

Lo que `nano dev` hace automáticamente:
1. Compila el binario de cada nodo en `.nano/bin/<node-name>`.
2. Inicia cada nodo en orden de `depends_on` e inyecta variables de entorno (`NANO_NODE_NAME`, `NANO_NODE_ROLE`, `NANO_LABEL`, `NANO_SERVICE_ADDR`, `NANO_CLIENT_ADDR`, `NANO_HEALTH_ADDR`, `NANO_SEED_ADDR`, `NANO_NODE_ID`, además de cualquier valor explícito definido bajo `env:` en `nano.yaml`).
3. Consulta el endpoint `http://<health_addr>/readyz` de cada nodo hasta que devuelve HTTP `200` antes de arrancar los nodos dependientes.
4. Multiplexa todos los flujos de stdout y stderr con prefijos `[node-name]` diferenciados por color (desactívalo con `--no-color` o `NO_COLOR=1`).
5. Supervisa cambios en `.go`, `go.mod`, `go.sum` y `nano.yaml`, agrupa guardados rápidos (debounce), recompila y reinicia limpiamente la topología (manteniendo activo el observador si ocurre un error transitorio de compilación).
6. Al pulsar `Ctrl+C` (`SIGINT`/`SIGTERM`), drena y detiene los nodos en orden de cierre ordenado (`edge`/`unified` -> `domain` -> `seed`).

Flags útiles:
- `--no-watch`: Desactiva la vigilancia de archivos y la recarga en caliente.
- `--only seed,edge-1`: Ejecuta únicamente un subconjunto de nodos de `nano.yaml`. Si se omite la opción, se inician todos los nodos. Una lista vacía explícita (por ejemplo, `--only ", ,"`) produce un error antes de compilar los nodos.
- `--poll 500ms`: Ajusta el intervalo de sondeo del observador de archivos.
- `--ready-timeout 30s`: Ajusta el tiempo máximo de espera de disponibilidad `/readyz` por nodo.
- `--docker`: Delega la ejecución de la topología a `docker compose up --build`.

### `nano dev --mtls` (v0.13+)

Usa la plantilla de clúster v0.13 y su biblioteca en Linux o macOS. Migra primero los puntos de entrada y las exclusiones de proyectos antiguos. Solo se admite un Seed y direcciones de bucle local, sin `--docker`, `--only`, argumentos ni redefiniciones de `NANO_*`.

```bash
nano init arena --template cluster -m example.com/arena
cd arena
go mod tidy
nano dev --mtls
```

La CLI reutiliza la CA del proyecto (30 días) y claves individuales (certificados de 24 horas) en `.nano/mtls/`. Reinicia en la última hora para renovar o después de `nano add node` para emitir otro certificado. Detén todos los nodos y ejecuta `nano dev --mtls --mtls-reset` para cambiar la CA. No se sobrescriben claves antiguas. Excluye `.nano/` de Git y Docker. No lo despliegues ni instales la CA en el sistema. Los procesos de una misma cuenta no están aislados.

`-nano-mtls` → `NANO_CLUSTER_CA_FILE`, `NANO_CLUSTER_CERT_FILE`, `NANO_CLUSTER_KEY_FILE` · [gRPC mTLS](./transports_and_security.md)

---

## Diagnóstico de topología en vivo (`nano stats`)

Consulta `/healthz`, `/readyz` y `/stats` de forma concurrente en todos los nodos definidos en `nano.yaml` (o en direcciones explícitas):

```bash
# Descubre todos los endpoints health_addr a partir de nano.yaml
nano stats

# Consulta continuamente cada 2 segundos
nano stats --watch 2s

# Emite JSON estructurado (o NDJSON cuando se combina con --watch)
nano stats --json
nano stats --watch 2s --json

# Consulta nodos remotos o ad-hoc sin un archivo nano.yaml (el rol en vivo se lee de /stats)
nano stats 127.0.0.1:28080 127.0.0.1:28081 127.0.0.1:28082
```

Ejemplo de salida en formato tabla:

```text
NODE    ROLE    ADDR             STATUS  CONNS  SESSIONS  QUEUE  MEMBERS  SERVICES
seed    seed    127.0.0.1:28080  ready   0      0         0      3        -
room-1  domain  127.0.0.1:28082  ready   2      42        0      3        room
edge-1  edge    127.0.0.1:28081  ready   42     42        0      3        -
```

En modo de consulta única (sin `--watch`), `nano stats` termina con código de salida `0` únicamente cuando todos los nodos objetivo son accesibles, están saludables y listos, lo que facilita integrarlo en comprobaciones rápidas de despliegue y CI.

## Próximos pasos

- Lee [Primeros pasos](./get_started.md) para profundizar en componentes, manejadores de 3 argumentos, sesiones y grupos.
- Lee [Patrones de diseño](./design_patterns.md) para aprender planificación en 4 niveles, `scheduler.Async`/`Result`, `scheduler.Actor` y `Session.Call` transparente a la ubicación.
- Lee [Clúster distribuido](./clustering.md) para configurar el particionamiento (sharding), `Session.Call`, sincronización automática de sesiones modificadas (`Session.SyncIfDirty` / `Session.Sync`) y `cluster.Discovery` intercambiable.
- Lee [Observabilidad y operaciones](./observability_and_operations.md) para sondas de Kubernetes y pruebas E2E en contenedores.
