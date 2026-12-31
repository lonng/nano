---
title: Referencia de configuración
description: "Referencia completa de API para cada nano.Option, component.Option, método de session y primitiva de scheduler."
group: reference
order: 10
---

# Referencia de configuración

Esta referencia recopila todas las opciones del servidor en el paquete `nano`, las opciones de registro de componentes en el paquete `component` y las APIs principales de tiempo de ejecución en `session` y `scheduler`.

## Opciones del servidor (`nano.Option`)

Pasa estas opciones funcionales a `nano.Listen(addr, opts...)`.

### Núcleo y serialización

| Opción | Valor predeterminado | Descripción |
| --- | --- | --- |
| `WithComponents(c *component.Components)` | Vacío | Registra los componentes servidos localmente por este nodo. |
| `WithSerializer(s serialize.Serializer)` | `protobuf.NewSerializer()` | Serializador de cargas útiles para argumentos de manejadores, respuestas y eventos push (`serialize/protobuf` o `serialize/json`). |
| `WithDictionary(dict map[string]uint16)` | Deshabilitado | Mapa estático de compresión de rutas; calcula automáticamente un `dictVersion` SHA-256 de 16 caracteres. |
| `WithTimerPrecision(d time.Duration)` | `1s` | Intervalo de tick de los temporizadores del planificador global. Genera panic si es `< 1ms`. |
| `WithDebugMode()` | `false` | Activa el registro detallado interno de conexiones y mensajes. |
| `WithLogger(l log.Logger)` | `log` estándar | Sustituye el logger interno de Nano. |

### Transportes y TLS

| Opción | Valor predeterminado | Descripción |
| --- | --- | --- |
| `WithClientAddr(addr string)` | `addr` en modo standalone | Dirección de escucha TCP/WebSocket orientada a clientes en nodos Gate o Standalone. |
| `WithIsWebsocket(enable bool)` | `false` | Habilita el transporte WebSocket (`ws://` o `wss://`) en lugar de TCP puro. |
| `WithHybridTransport(enable bool)` | `false` | Habilita la multiplexación TCP puro + WebSocket en un solo puerto. |
| `WithWSPath(path string)` | `""` (`"/"`) | Ruta HTTP registrada para actualizaciones WebSocket (por ejemplo, `"/nano"`). |
| `WithCheckOriginFunc(fn func(*http.Request) bool)` | Permitir todos | Validador de cabecera `Origin` para solicitudes entrantes de actualización WebSocket. |
| `WithTLSConfig(cert, key string)` | Texto plano | Habilita TLS 1.2+ tanto en listeners TCP TLS nativos como en WSS (`WithTSLConfig` se conserva como alias retrocompatible). |
| `WithTransport(t cluster.Transport)` | `cluster.TCPTransport` | Conecta un transporte `net.Listener` personalizado (KCP, QUIC, sockets Unix). |

### Handshake, gobernanza y rendimiento

| Opción | Valor predeterminado | Descripción |
| --- | --- | --- |
| `WithHeartbeatInterval(d time.Duration)` | `30s` | Intervalo de ping de heartbeat hacia clientes (timeout en `2 * d`) e intervalo de keepalive entre miembros del clúster (expulsión tras `4 * d`). |
| `WithHandshakeTimeout(d time.Duration)` | `0` (deshabilitado) | Tiempo límite de lectura aplicado a conexiones recién aceptadas hasta recibir `HandshakeAck`. |
| `WithHandshakeValidator(fn)` | Sin operación | Valida los bytes JSON del handshake entrante antes de completarlo. |
| `WithHandshakeHandler(fn)` | `nil` | Valida los bytes del handshake y devuelve opcionalmente un objeto `"user"` personalizado o `*cluster.HandshakeError` (`500`/`501`). |
| `WithMaxConnections(n int64)` | `0` (ilimitado) | Limita el número máximo de conexiones concurrentes de clientes aceptadas por este nodo. |
| `WithIPFilter(fn func(net.Addr) bool)` | `nil` | Rechaza las conexiones entrantes cuando `fn` devuelve `false`. |
| `WithSingleSession(reason ...string)` | Deshabilitado | Expulsa automáticamente sesiones anteriores vinculadas al mismo UID (motivo predeterminado: `"duplicate login"`). |
| `WithWriteBacklog(size int)` | `16` | Capacidad del canal de salida por sesión; los valores `<= 0` se ignoran. |
| `WithWriteFlushInterval(d time.Duration)` | `0` (inmediato) | Habilita la coalescencia de escrituras TCP por sesión, vaciando cada `d` (o al alcanzar 64 KiB). |

### Interceptores, errores y observabilidad

| Opción | Valor predeterminado | Descripción |
| --- | --- | --- |
| `WithPipeline(p pipeline.Pipeline)` | `nil` | Adjunta interceptores de mensajes entrantes y salientes. |
| `WithMiddleware(mw ...pipeline.Middleware)` | Ninguno | Añade middlewares envolventes ejecutados alrededor de cada manejador de componente local. |
| `WithErrorHandler(fn)` | Registrar error | Se invoca en la goroutine del planificador del manejador siempre que un manejador devuelve un error o sufre un panic. |
| `WithMetrics(m cluster.Metrics)` | `nil` | Adjunta callbacks de ciclo de vida y latencia (`cluster.MetricsHooks`). |
| `WithHealthAddr(addr string)` | Deshabilitado | Inicia un servidor HTTP que expone `/healthz`, `/readyz` y `/stats`. |

### Clúster y descubrimiento de servicios

| Opción | Valor predeterminado | Descripción |
| --- | --- | --- |
| `WithMaster()` | `false` | Configura el nodo como el Master integrado del clúster. |
| `WithAdvertiseAddr(addr string, retry ...time.Duration)` | `""` (reintento `3s`) | Dirección del servicio Master en la que se registran los nodos Gate y Backend. |
| `WithLabel(label string)` | `""` | Etiqueta legible del nodo expuesta en los metadatos del clúster y en `/stats`. |
| `WithNodeId(id uint64)` | PID del SO | ID de nodo Snowflake único para la generación de IDs de sesión en múltiples nodos Gate. |
| `WithCustomerRemoteServiceRoute(fn)` | Selección aleatoria | Selector determinista personalizado de nodos Backend para particionamiento con estado. |
| `WithRPCTimeout(d time.Duration)` | `10s` | Tiempo límite de contexto para llamadas gRPC entre nodos (`<= 0` desactiva el timeout). |
| `WithGrpcOptions(opts ...grpc.DialOption)` | Credenciales sin cifrar | Añade opciones de conexión gRPC personalizadas (como mTLS) para enlaces entre nodos. |
| `WithUnregisterCallback(fn)` | `nil` | Se invoca en el nodo Master cuando un par se da de baja o excede el tiempo de espera. |
| `WithDiscovery(d cluster.Discovery)` | Master integrado | Conecta un backend externo de descubrimiento de servicios (etcd, Consul, NATS, Kubernetes). |

## Opciones de componente (`component.Option`)

Pasa estas opciones a `components.Register(comp, opts...)`:

| Opción | Descripción |
| --- | --- |
| `component.WithName(name string)` | Sobrescribe el nombre de servicio predeterminado derivado del nombre del tipo struct. |
| `component.WithNameFunc(fn func(string) string)` | Transforma los nombres de los métodos manejadores exportados (por ejemplo, `strings.ToLower`). |
| `component.WithSchedulerName(key string)` | Despacha las llamadas al `scheduler.LocalScheduler` almacenado bajo `key` en la sesión. |

## APIs principales de tiempo de ejecución

### `*session.Session`

| Método | Descripción |
| --- | --- |
| `ID() int64` / `UID() int64` | Devuelve el ID de sesión Snowflake y el ID de usuario de aplicación vinculado. |
| `Bind(uid int64) error` | Vincula un UID positivo a la sesión y dispara `session.Lifetime.OnBound` (y la expulsión de `WithSingleSession` si está activada). |
| `Response(v any) error` / `ResponseMID(mid uint64, v any) error` | Envía una respuesta al ID de mensaje de la solicitud actual o a uno capturado explícitamente. |
| `Push(route string, v any) error` | Envía al cliente un evento iniciado por el servidor. |
| `Call(ctx, route, req, resp) error` | Invoca una RPC síncrona en el ámbito de la sesión sobre un servicio local o remoto con decodificación de respuesta tipada. |
| `RPC(route string, v any) error` | Envía una notificación de disparo y olvido en el ámbito de la sesión a un servicio remoto, devolviendo errores de enrutamiento o transporte. |
| `Sync() error` | Sincroniza el UID vinculado y el estado clave-valor de la sesión desde un nodo Backend de vuelta al nodo Gate de origen. |
| `Kick(reason string) error` | Envía una notificación `packet.Kick` a nivel de protocolo y cierra la conexión del cliente. |
| `Close()` | Cierra la sesión sin enviar una trama `Kick`. |
| `RemoteAddr() net.Addr` | Devuelve la dirección remota auténtica del cliente (preservada también en los nodos Backend). |
| `Router() *session.Router` | Expone las asociaciones persistentes de servicio a backend (`Bind`, `Find`, `Delete`, `DeleteAddress`, `Addresses`). |
| `Set` / `Remove` / `Clear` / `State` / `Restore` | Almacenamiento clave-valor tipado y seguro para concurrencia (`Int`, `Int64`, `String`, `Bool`, `Float64`, `Value`, etc.). |

### `scheduler`

| Símbolo | Descripción |
| --- | --- |
| `scheduler.PushTask(task)` | Encola una función de cierre en la goroutine principal única de lógica de Nano. |
| `scheduler.QueueLen() int` | Devuelve la profundidad pendiente actual de la cola del planificador global. |
| `scheduler.NewTimer(interval, fn)` / `NewAfterTimer(delay, fn)` | Crea temporizadores periódicos o de un solo disparo ejecutados en la goroutine del planificador. |
| `scheduler.LocalScheduler` | Interfaz (`Schedule(Task)`) para ejecución concurrente por sala o por entidad. |
| `scheduler.NewKeyedQueue[K]()` | Cola serie FIFO genérica por clave con `Enqueue`, `EnqueueContext`, aislamiento de panics y liberación automática de carriles inactivos. |
