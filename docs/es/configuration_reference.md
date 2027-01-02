---
title: Referencia de configuración
description: "Referencia completa de API para cada nano.Option, component.Option, método de session y primitiva de scheduler."
group: reference
order: 10
---

# Referencia de configuración

Esta referencia recopila todas las opciones del servidor en el paquete `nano`, las opciones de registro de componentes en el paquete `component` y las APIs principales de tiempo de ejecución en `session`, `scheduler`, `codec`, `pipeline` y `nanotest`.

## Opciones del servidor (`nano.Option`)

Pasa estas opciones funcionales a `nano.Listen(addr, opts...)`.

### Núcleo y serialización

| Opción | Valor predeterminado | Descripción |
| --- | --- | --- |
| `WithComponent(comp component.Component, opts ...component.Option)` | Ninguno | Registra un único componente y sus opciones directamente en el nodo sin necesidad de construir manualmente un `component.Registry`. |
| `WithRegistry(reg *component.Registry)` | `Registry` vacío | Registra un `component.Registry` preconstruido servido localmente por este nodo. |
| `WithCodec(c codec.Codec)` | `codec.Protobuf()` | Códec de carga útil para argumentos de manejadores, respuestas y eventos push (`codec.Protobuf()`, `codec.JSON()` o un `codec.Codec` personalizado). |
| `WithDictionary(dict map[string]uint16)` | Deshabilitado | Mapa estático de compresión de rutas; calcula automáticamente un `dictVersion` SHA-256 de 16 caracteres. |
| `WithTimerPrecision(precision time.Duration)` | `1s` | Intervalo de tick de los temporizadores del planificador global. Genera panic si es `< 1ms`. |
| `WithDebug()` | `false` | Activa el registro detallado interno de diagnóstico. |
| `WithLogger(l nano.Logger)` | `log` estándar | Sustituye el logger interno de Nano (`Println`, `Fatal`, `Fatalf` — implementado por `*log.Logger`). |

### Transportes y TLS

| Opción | Valor predeterminado | Descripción |
| --- | --- | --- |
| `WithClientAddr(addr string)` | `addr` en modo Unified | Dirección de escucha TCP, TLS, WebSocket o híbrida orientada a clientes en nodos Unified o Edge. |
| `WithWebSocket()` | `false` | Habilita el transporte WebSocket (`ws://` o `wss://`) en lugar de TCP puro. |
| `WithHybridTransport()` | `false` | Habilita la multiplexación TCP puro + WebSocket en un solo puerto. |
| `WithWSPath(path string)` | `""` (`"/"`) | Ruta HTTP registrada para actualizaciones WebSocket (por ejemplo, `"/nano"`). |
| `WithCheckOrigin(fn func(*http.Request) bool)` | Permitir todos | Validador de cabecera `Origin` para solicitudes entrantes de actualización WebSocket. |
| `WithTrustedWebSocketProxies(prefixes ...netip.Prefix)` | `nil` | Confiar solo en las redes de proxy indicadas para la dirección WebSocket. |
| `WithTLS(certFile, keyFile string)` | Texto plano | Habilita TLS 1.2+ tanto en listeners TCP TLS nativos como en WSS. |
| `WithTransport(t cluster.Transport)` | `cluster.TCPTransport` | Conecta un transporte `net.Listener` personalizado (KCP, QUIC, sockets Unix). |

### Handshake, gobernanza y rendimiento

| Opción | Valor predeterminado | Descripción |
| --- | --- | --- |
| `WithHeartbeatInterval(d time.Duration)` | `30s` | Intervalo de ping de heartbeat hacia clientes (timeout en `2 * d`) e intervalo de keepalive entre miembros del clúster (expulsión tras `4 * d`). |
| `WithHandshakeTimeout(d time.Duration)` | `0` (deshabilitado) | Tiempo límite de lectura aplicado a conexiones recién aceptadas hasta recibir `HandshakeAck`. |
| `WithHandshakeValidator(fn func(*session.Session, []byte) error)` | Sin operación | Valida los bytes JSON del handshake entrante antes de completarlo. |
| `WithHandshakeHandler(fn func(*session.Session, []byte) (any, error))` | `nil` | Valida los bytes del handshake y devuelve opcionalmente un objeto `"user"` personalizado o `*cluster.HandshakeError` (`500`/`501`). |
| `WithMaxConnections(maxConns int64)` | `0` (ilimitado) | Limita el número máximo de conexiones concurrentes de clientes aceptadas por este nodo. |
| `WithIPFilter(fn func(net.Addr) bool)` | `nil` | Rechaza las conexiones entrantes cuando `fn` devuelve `false`. |
| `WithSingleSession(reason ...string)` | Deshabilitado | Expulsa automáticamente sesiones anteriores vinculadas al mismo UID (motivo predeterminado: `"duplicate login"`). |
| `WithWriteBacklog(size int)` | `16` | Capacidad del canal de salida por sesión; los valores `<= 0` se ignoran. |
| `WithWriteFlushInterval(d time.Duration)` | `0` (inmediato) | Habilita la coalescencia de escrituras TCP por sesión, vaciando cada `d` (o al alcanzar 64 KiB). |

### Interceptores, errores y observabilidad

| Opción | Valor predeterminado | Descripción |
| --- | --- | --- |
| `WithPipeline(p pipeline.Pipeline)` | `nil` | Adjunta interceptores de mensajes entrantes y salientes. |
| `WithMiddleware(mw ...pipeline.Middleware)` | Ninguno | Añade middlewares envolventes ejecutados alrededor de cada manejador de componente local. |
| `WithErrorHandler(fn func(ctx context.Context, s *session.Session, route string, err error))` | Registrar error | Se invoca en el carril del planificador del manejador siempre que un manejador o una continuación `Result.Then` devuelve un error o sufre un panic. |
| `WithMetrics(m cluster.Metrics)` | `nil` | Adjunta callbacks de ciclo de vida y latencia (`cluster.MetricsHooks`). |
| `WithHealthAddr(addr string)` | Deshabilitado | Inicia un servidor HTTP de diagnóstico que expone `/healthz`, `/readyz` y `/stats`. |

### Clúster y descubrimiento de servicios

| Opción | Valor predeterminado | Descripción |
| --- | --- | --- |
| `WithSeed()` | `false` | Habilita el plano de control Seed integrado para el registro de miembros, heartbeats y difusiones de topología. |
| `WithSeedAddr(addr string, retryInterval ...time.Duration)` | `""` (reintento `3s`) | Dirección del nodo Seed en la que se registran los nodos Edge y Domain. |
| `WithLabel(label string)` | `""` | Etiqueta legible del nodo expuesta en los metadatos del clúster y en `/stats`. |
| `WithNodeID(nodeID uint64)` | PID del SO | ID de nodo Snowflake único para la generación de IDs de sesión en múltiples nodos Edge (invoca `session.ResetNodeID`). |
| `WithRemoteServiceRoute(route cluster.RemoteServiceRoute)` | Selección aleatoria | Selector determinista personalizado de nodos Domain para particionamiento con estado. |
| `WithRPCTimeout(d time.Duration)` | `10s` | Tiempo límite de contexto para llamadas gRPC entre nodos (`<= 0` desactiva el timeout). |
| `WithGRPCOptions(opts ...grpc.DialOption)` | Credenciales sin cifrar | Solo configura conexiones salientes; no protege el servidor gRPC. |
| `WithClusterMTLS(caFile, certFile, keyFile string)` | Desactivado | TLS mutuo para RPC del clúster; tres archivos PEM. [TLS 1.3](./transports_and_security.md) |
| `WithOnMemberRemoved(fn func(member cluster.Member))` | `nil` | Se invoca en el nodo Seed cuando un par se da de baja o excede el tiempo de espera. |
| `WithDiscovery(d cluster.Discovery)` | Seed integrado | Conecta un proveedor externo de descubrimiento de servicios (etcd, Consul, NATS, Kubernetes). |

### Errores centinela y tipos (`nano`)

| Símbolo | Descripción |
| --- | --- |
| `nano.Logger` | Interfaz de registro (`Println`, `Fatal`, `Fatalf`) aceptada por `WithLogger`. |
| `nano.Group` / `nano.NewGroup(name)` | Grupo de sesiones seguro para concurrencia (`Add`, `Leave`, `LeaveAll`, `Broadcast`, `Multicast`, `Member`, `Members`, `FindMember`, `Contains`, `Count`, `Close`). |
| `nano.ErrGroupClosed` | Devuelto al operar sobre un `Group` ya cerrado o al cerrarlo de nuevo. |
| `nano.ErrMemberNotFound` | Devuelto cuando una sesión o UID solicitado no está presente en un `Group`. |
| `nano.ErrSessionDuplication` | Devuelto al añadir una sesión que ya forma parte de un `Group`. |

## Registro y opciones de componentes (`component`)

Construye un registro con `component.NewRegistry()` y pasa opciones a `reg.Register(comp, opts...)` o `nano.WithComponent(comp, opts...)`:

| Símbolo | Descripción |
| --- | --- |
| `component.Base` | Implementación predeterminada sin operación de `component.Component` (`Init`, `AfterInit`, `BeforeShutdown`, `Shutdown`). |
| `component.SessionCloser` | Interfaz opcional (`OnSessionClosed(s *session.Session)`) invocada en el propio carril del planificador del componente cuando se cierra una sesión. |
| `component.NewRegistry() *Registry` | Crea un registro ordenado de componentes que se pasa a `nano.WithRegistry`. |
| `component.WithName(name string)` | Sobrescribe el nombre de servicio predeterminado derivado del nombre del tipo struct. |
| `component.WithNameFunc(fn func(string) string)` | Transforma los nombres de los métodos manejadores exportados (por ejemplo, `strings.ToLower`). |
| `component.WithDedicatedScheduler()` | Vincula el componente a su propio carril dedicado `scheduler.Lane` de una sola goroutine. |
| `component.WithKeyedScheduler(keyFn component.KeyFunc)` | Vincula el componente a una `scheduler.KeyedQueue[string]` indexada por `keyFn(s)`. |
| `component.WithUIDScheduler()` | Atajo para planificación por clave serializada por UID vinculado (usa el ID de sesión como respaldo si no está vinculado). |
| `component.WithSessionScheduler()` | Atajo para planificación por clave serializada por ID de sesión. |
| `component.WithConcurrent()` | Ejecuta cada invocación de manejador en su propia goroutine para componentes de E/S sin estado. |
| `component.WithSchedulerResolver(fn component.SchedulerResolverFunc)` | Resuelve dinámicamente un `scheduler.Scheduler` por sesión en el momento del despacho. |

## APIs principales de tiempo de ejecución

### `session` y `*session.Session`

| Símbolo / Método | Descripción |
| --- | --- |
| `s.ID() int64` / `s.UID() int64` | Devuelve el ID de sesión Snowflake y el ID de usuario de aplicación vinculado. |
| `s.Bind(uid int64) error` | Vincula un UID positivo (devuelve `session.ErrInvalidUID` si `uid < 1`), marca la sesión como modificada y dispara `session.Lifetime.OnBound` (y la expulsión de `WithSingleSession` si está activada). |
| `s.Context() context.Context` | Devuelve un contexto que se cancela automáticamente al ejecutar `Close()`, `Kick()` o `Lifetime.Close()`. |
| `s.Respond(ctx context.Context, v any) error` | Responde al MID de solicitud inmutable transportado en `ctx` (devuelve `session.ErrReplyAlreadySent` ante respuesta duplicada y `session.ErrNoRequestMID` en Notify). |
| `s.Push(route string, v any) error` | Envía al cliente un evento iniciado por el servidor. |
| `s.Call(ctx, route, req, resp) error` | RPC transparente a la ubicación: despacha al carril del componente de destino cuando es local (en línea si es el mismo carril para evitar auto-interbloqueos), o reenvía por gRPC cuando es remoto. |
| `s.Notify(route string, v any) error` | Envía una notificación de disparo y olvido en el ámbito de la sesión a un servicio local o remoto, devolviendo errores de enrutamiento o transporte. |
| `s.Sync() error` / `s.SyncIfDirty() error` / `s.MarkClean()` | Sincroniza el UID vinculado y el estado clave-valor desde un nodo Domain de vuelta al nodo Edge; el despachador del clúster llama automáticamente a `SyncIfDirty()` al finalizar el manejador. |
| `s.Kick(reason string) error` / `s.Close()` | Envía una notificación `packet.Kick` a nivel de protocolo y cierra, o cierra silenciosamente; ambos cancelan `s.Context()`. |
| `s.RemoteAddr() net.Addr` / `s.Router() *session.Router` | Dirección remota auténtica del cliente y asociaciones persistentes de servicio a nodo Domain (`Bind`, `Find`, `Delete`, `DeleteAddress`, `Addresses`). |
| `s.Set` / `s.Has` / `s.Delete` / `s.Clear` / `s.State` / `s.Restore` | Almacenamiento clave-valor seguro para concurrencia (`Set` y `Delete` marcan como modificada) con getters tipados (`Int`, `Int8`..`Int64`, `Uint`, `Uint8`..`Uint64`, `Float32`, `Float64`, `String`, `Value`). |
| `session.FromContext(ctx)` / `MIDFromContext(ctx)` / `RouteFromContext(ctx)` | Extrae `*Session`, el MID de solicitud inmutable y la ruta desde el `context.Context` de un manejador. |
| `session.Connections` / `session.ResetNodeID(id uint64)` | Contador de conexiones activas y generador distribuido de IDs Snowflake (reemplaza al paquete `service` eliminado). |
| `session.Lifetime` | Hooks globales de ciclo de vida (`OnClosed`, `OnBound`, `Close`). |

### `scheduler`

| Símbolo | Descripción |
| --- | --- |
| `scheduler.Run()` / `scheduler.Close()` | Ejecuta (reiniciable) y detiene el bucle global principal de lógica de Nano en una sola goroutine. |
| `scheduler.Global()` / `scheduler.Concurrent()` | Devuelve el `IdentifiedScheduler` global o un `Scheduler` concurrente sin estado por tarea. |
| `scheduler.Post(task)` / `scheduler.PostContext(ctx, task)` / `scheduler.QueueLen()` | Encola una función de cierre en el bucle del planificador global e informa la profundidad pendiente de la cola. |
| `scheduler.Every(interval, fn)` / `After(delay, fn)` / `Repeat(interval, count, fn)` / `ScheduleCondition(cond, fn)` | Crea temporizadores periódicos, de un solo disparo, de conteo fijo o con condición personalizada en el planificador global. |
| `scheduler.NewLane() *Lane` | Carril serie dedicado de una sola goroutine a prueba de panics (`Schedule`, `After`, `Every`, `QueueLen`, `LaneID`, `Close`, `Closed`). |
| `scheduler.NewKeyedQueue[K]() *KeyedQueue[K]` | Cola serie FIFO genérica por clave (`Enqueue`, `Submit`, `After`, `Every`, `Lane`, `ActiveKeys`, `Close`) con aislamiento de panics y liberación automática de carriles inactivos. |
| `scheduler.Async[T](ctx, fn) *Result[T]` | Lanza trabajo asíncrono fuera del carril y devuelve un futuro tipado con `.Await(ctx)`, `.Then(fn)`, `scheduler.ThenMap`, `.Done()` y `scheduler.ReadyResult`. |
| `scheduler.NewActor[K, S](factory) *Actor[K, S]` | Gestiona estado de entidad `S` por clave en un carril serie mediante `scheduler.Do`, `Exec`, `Post`, `Delete`, `After`, `Every`, `Lane`, `ActiveKeys` y `Close`. |
| `scheduler.FromContext(ctx)` / `WithScheduler(ctx, s)` / `LaneID(s)` / `LaneIDFromContext(ctx)` | Inspecciona o adjunta el `Scheduler` activo y el identificador de carril en un contexto. |

### `codec`, `pipeline` y `nanotest`

| Paquete / Símbolo | Descripción |
| --- | --- |
| `codec.Protobuf()` / `codec.JSON()` | Implementaciones integradas sin estado de `codec.Codec` (`Protobuf()` es la predeterminada) pasadas a `nano.WithCodec`. |
| `pipeline.New()` / `pipeline.HandlerFunc` / `pipeline.Middleware` | Canales componibles `Inbound()`/`Outbound()` y middlewares envolventes que utilizan `func(ctx context.Context, s *session.Session, msg *pipeline.Message) error`. |
| `nanotest.NewSession()` / `nanotest.NewNetworkEntity()` | Crea un `*session.Session` en memoria seguro para concurrencia y un `*nanotest.NetworkEntity` con registro de eventos para pruebas unitarias. |
| `nanotest.NewRequestContext(s, mid, route, sched)` | Construye un `context.Context` de solicitud inmutable para invocar manejadores de componentes directamente en pruebas unitarias. |
