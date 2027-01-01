---
title: Patrones de diseño
description: "Guía de referencia sobre el modelo de concurrencia diseñado para el éxito de Nano, planificación de componentes en 4 niveles, E/S asíncrona libre de carreras, Actors y llamadas transparentes a la ubicación."
group: start
order: 20
---

# Patrones de diseño

Nano está diseñado en torno a un **modelo de concurrencia diseñado para el éxito (*pit-of-success*)**: el código más natural e idiomático que escribes resulta automáticamente libre de condiciones de carrera, libre de interbloqueos (*deadlocks*) y transparente a la ubicación —tanto al ejecutarse dentro de un único proceso Unified como al escalar horizontalmente entre nodos Edge y Domain.

Esta guía cubre los patrones arquitectónicos fundamentales para construir servidores listos para producción con Nano.

## 1. El modelo de concurrencia diseñado para el éxito

Los servidores de videojuegos y mensajería en tiempo real suelen sufrir tres clases recurrentes de errores:
1. **Condiciones de carrera sobre estado compartido** entre manejadores de mensajes, callbacks de temporizadores, finalizaciones de E/S asíncrona y hooks de desconexión de sesiones.
2. **Corrupción de la correlación de solicitudes (MID)** cuando llega una segunda solicitud por la misma conexión mientras un manejador asíncrono todavía espera una base de datos o una llamada RPC.
3. **Interbloqueos entre componentes** cuando un componente invoca a otro de forma síncrona entre goroutines serie.

Nano elimina las tres por construcción:

- **Contextos de solicitud inmutables (`ctx`)**: Cada solicitud entrante recibe un `context.Context` que transporta `*session.Session` (`session.FromContext`), su ID de mensaje de solicitud inmutable (`session.MIDFromContext`), la ruta (`session.RouteFromContext`) y el planificador activo (`scheduler.FromContext`). Devolver `(*Resp, error)` responde automáticamente con ese MID exacto, y llamar explícitamente a `s.Respond(ctx, v)` garantiza respuestas como máximo una vez (`session.ErrReplyAlreadySent`) y rechaza respuestas en solicitudes `Notify` (`session.ErrNoRequestMID`).
- **Contextos de sesión con cancelación automática**: `s.Context()` se cancela automáticamente cuando se ejecutan `s.Close()`, `s.Kick()` o `session.Lifetime.Close()`, y cada `ctx` de solicitud deriva de `s.Context()` —de modo que las consultas a bases de datos y RPC aguas abajo se abortan con prontitud cuando un jugador se desconecta.
- **Carriles serie vinculados a componentes**: Cada componente declara su nivel de concurrencia una sola vez al registrarse. Los manejadores, los hooks de desconexión `component.SessionCloser`, los temporizadores vinculados al carril y las continuaciones `scheduler.Async(...).Then(...)` se ejecutan todos en el **propio carril** del componente.
- **`s.Call` transparente a la ubicación**: Las llamadas entre componentes mediante `s.Call(ctx, "Svc.Method", req, &resp)` se despachan al carril del componente de destino cuando es local (ejecutándose **en línea** si ya se está en ese mismo carril para evitar auto-interbloqueos) y se reenvían de forma transparente por gRPC cuando es remoto.

## 2. Ciclo de vida de componentes y limpieza de desconexión en el mismo carril

Organiza la lógica de dominio en componentes cohesivos (`Auth`, `Lobby`, `Room`, `Inventory`, `Guild`). Incrusta `component.Base` y separa con claridad las fases del ciclo de vida:

- **`Init()`**: Reserva mapas internos, colas o instancias de `scheduler.Actor` y conecta dependencias.
- **`AfterInit()`**: Inicia temporizadores (`scheduler.Every`, `lane.Every`, `actor.Every`) y establece referencias cruzadas hacia otros componentes ya inicializados.
- **`BeforeShutdown()`**: Detiene temporizadores, vuelca estado pendiente y notifica a los jugadores conectados.
- **`Shutdown()`**: Cierra pools externos (bases de datos, cachés, colas) e instancias personalizadas de `scheduler.Lane` / `KeyedQueue` / `Actor`.

Nano invoca `BeforeShutdown` y `Shutdown` en orden inverso al de registro, siguiendo la misma semántica que `defer` en Go.

### Prefiere `component.SessionCloser` frente a `OnClosed` global

Cuando un componente utiliza un planificador dedicado o por clave, modificar mapas propiedad del componente dentro de un callback global `session.Lifetime.OnClosed` provoca una condición de carrera entre goroutines. En su lugar, implementa `component.SessionCloser`:

```go
type Room struct {
	component.Base
	group   *nano.Group
	players map[int64]*Player
}

// OnSessionClosed se ejecuta exactamente en el carril del planificador de Room —sin necesidad de mutex.
func (r *Room) OnSessionClosed(s *session.Session) {
	delete(r.players, s.ID())
	_ = r.group.Leave(s)
}
```

> [!TIP]
> Reserva `session.Lifetime.OnClosed` y `session.Lifetime.OnBound` para infraestructura transversal (métricas, registro de auditoría, registros de conexiones) cuyo estado ya sea seguro para concurrencia. Usa `component.SessionCloser` para el estado propiedad de cada componente.

## 3. Planificación vinculada a componentes en 4 niveles

Elige el nivel de aislamiento adecuado para cada componente al registrarlo con `nano.WithComponent` o `component.NewRegistry().Register`:

| Nivel | Opción | Primitiva subyacente | Ideal para | Bloqueo de estado |
| --- | --- | --- | --- | --- |
| **1. Serie global** | *(predeterminado)* | `scheduler.Global()` | La mayor parte de la lógica de juego, servidores pequeños/medianos, estado entre componentes en un solo bucle | Ninguno (una sola goroutine) |
| **2. Carril dedicado** | `component.WithDedicatedScheduler()` | `scheduler.Lane` | Subsistemas independientes de alta carga (matchmaker, centro de chat, tabla de clasificación) | Ninguno dentro del componente |
| **3. Carriles serie por clave** | `component.WithKeyedScheduler(fn)`<br>`component.WithUIDScheduler()`<br>`component.WithSessionScheduler()` | `scheduler.KeyedQueue[string]` | Paralelismo por sala, por jugador o por gremio entre núcleos de CPU | Ninguno por clave |
| **4. Concurrente sin estado** | `component.WithConcurrent()` | Goroutine por solicitud | Pasarelas de E/S pura, verificadores de autenticación, proxies de BD/HTTP de solo lectura | Debe ser sin estado o seguro para concurrencia |
| **Resolvedor personalizado** | `component.WithSchedulerResolver(fn)` | Cualquier `scheduler.Scheduler` | Enrutamiento dinámico de carril por sesión (por ejemplo, enrutar directamente a una `scheduler.Lane` o `actor.Lane(roomID)`) | Ninguno dentro del carril de destino |

```go
reg := component.NewRegistry()

// Nivel 1: Bucle global de una sola goroutine (predeterminado)
reg.Register(NewLobby())

// Nivel 2: Goroutine serie dedicada para matchmaking
reg.Register(NewMatchMaker(), component.WithDedicatedScheduler())

// Nivel 3: Un carril serie por cada ID de sala almacenado en la sesión
reg.Register(NewRoomService(), component.WithKeyedScheduler(func(s *session.Session) string {
	return s.String("room_id")
}))

// Atajos de Nivel 3: serializar estrictamente por UID o por ID de sesión
reg.Register(NewInventory(), component.WithUIDScheduler())
reg.Register(NewSessionGate(), component.WithSessionScheduler())

// Nivel 4: Goroutines por solicitud para E/S sin estado
reg.Register(NewAuthProxy(), component.WithConcurrent())

// Resolvedor personalizado: enrutar directamente a un Actor externo o a la Lane de una sala
reg.Register(NewArena(), component.WithSchedulerResolver(func(s *session.Session) scheduler.Scheduler {
	return arenaActor.Lane(s.String("arena_id"))
}))
```

### Temporizadores vinculados al carril

Los temporizadores globales (`scheduler.Every`, `scheduler.After`, `scheduler.Repeat`, `scheduler.ScheduleCondition`) se ejecutan en `scheduler.Global()`. Cuando poseas una instancia dedicada de `scheduler.Lane`, `scheduler.KeyedQueue[K]` o `scheduler.Actor[K, S]`, programa siempre los temporizadores a través del propio carril (`lane.Every`, `lane.After`, `queue.Every`, `queue.After`, `actor.Every`, `actor.After`) para que sus callbacks se ejecuten en el **mismo carril serie** que las mutaciones de la entidad.

## 4. E/S asíncrona libre de carreras con `scheduler.Async` y `Result[T]`

**Regla de oro para carriles serie (Niveles 1–3):** nunca bloquees una goroutine serie compartida con operaciones de SQL, Redis, HTTP o disco.

Nano ofrece `scheduler.Async[T](ctx, fn) *scheduler.Result[T]` con dos patrones ergonómicos de consumo:

### Patrón A: Continuación no bloqueante en el mismo carril (`.Then` / `ThenMap`)

Usa `.Then(...)` en carriles serie compartidos (`Global()`, `WithDedicatedScheduler()` o carriles por clave de sala) para que el carril continúe procesando de inmediato a otros jugadores mientras la E/S se ejecuta en segundo plano. Cuando el trabajo en segundo plano termina, Nano redirige `.Then(...)` de vuelta al **mismo carril exacto del planificador de origen** capturado de `ctx`:

```go
func (a *Account) LoadProfile(ctx context.Context, s *session.Session, req *LoadProfileReq) error {
	scheduler.Async(ctx, func(ctx context.Context) (*Profile, error) {
		// Se ejecuta en una goroutine worker; ctx se cancela automáticamente si el cliente se desconecta.
		return a.repo.Fetch(ctx, req.UserID)
	}).Then(func(profile *Profile, err error) error {
		// Se ejecuta de vuelta en el carril serie exacto de Account.
		if err != nil {
			return err // Se reenvía automáticamente a nano.WithErrorHandler en este carril.
		}
		a.online[req.UserID] = profile
		return s.Respond(ctx, &LoadProfileResp{Profile: profile})
	})
	return nil
}
```

Utiliza `scheduler.ThenMap(res, transformFn)` para encadenar transformaciones tipadas antes de un `.Then(...)` o `.Await(ctx)` final.

> [!IMPORTANT]
> Como `ctx` transporta el MID de solicitud inmutable, llamar a `s.Respond(ctx, ...)` dentro de `.Then(...)` siempre responde exactamente a la solicitud de origen —incluso si el cliente envió cinco solicitudes más mientras la consulta estaba en vuelo. Devolver un error desde `.Then(...)` lo enruta directamente a `nano.WithErrorHandler` con los mismos `ctx`, `s` y `route`.

### Patrón B: `Await(ctx)` en línea recta

Dentro de manejadores concurrentes sin estado (`component.WithConcurrent()`) o carriles por UID/por sesión donde se desea esperar la E/S de un único usuario sin bloquear a otros, puedes lanzar operaciones concurrentes y reunirlas con `.Await(ctx)`:

```go
func (p *ProfileGateway) Dashboard(ctx context.Context, s *session.Session, req *DashReq) (*DashResp, error) {
	profileRes := scheduler.Async(ctx, func(ctx context.Context) (*Profile, error) {
		return p.profiles.Fetch(ctx, req.UserID)
	})
	walletRes := scheduler.Async(ctx, func(ctx context.Context) (*Wallet, error) {
		return p.wallets.Fetch(ctx, req.UserID)
	})

	profile, err := profileRes.Await(ctx)
	if err != nil {
		return nil, err
	}
	wallet, err := walletRes.Await(ctx)
	if err != nil {
		return nil, err
	}
	return &DashResp{Profile: profile, Wallet: wallet}, nil
}
```

Para planificación manual de bajo nivel en el bucle global, también están disponibles `scheduler.Post(task)` y `scheduler.PostContext(ctx, task)`.

## 5. Propiedad de estado por entidad con `KeyedQueue[K]` y `Actor[K, S]`

### `scheduler.KeyedQueue[K]`

Cuando necesites ordenación FIFO por entidad fuera del despacho de manejadores de componentes (por ejemplo, webhooks en segundo plano, callbacks entre servicios o actualizaciones por billetera), usa `scheduler.KeyedQueue[K comparable]`:

```go
q := scheduler.NewKeyedQueue[int64]()
defer q.Close()

err := q.Submit(ctx, s.UID(), func() {
	// Se ejecuta estrictamente en serie para este UID; distintos UIDs se ejecutan en paralelo.
	// Los panics se recuperan automáticamente sin bloquear el carril.
})
```

`KeyedQueue` admite `Enqueue(key, fn)` de disparo y olvido, `Submit(ctx, key, fn)` consciente del contexto, `After`/`Every` vinculados al carril, `Lane(key)`, `ActiveKeys()`, aislamiento de panics y liberación automática de carriles de claves inactivas.

### `scheduler.Actor[K, S]`

Para entidades de dominio con estado (partidas, salas, gremios, subastas), `scheduler.Actor[K, S]` combina una `KeyedQueue[K]` con la creación perezosa de entidades mediante una función factoría. Los invocadores **nunca** mantienen un puntero directo a `S` fuera del carril del actor, eliminando las condiciones de carrera por construcción:

```go
type RoomState struct {
	ID      string
	Players map[int64]string
	Tick    int
}

rooms := scheduler.NewActor(func(roomID string) *RoomState {
	return &RoomState{ID: roomID, Players: make(map[int64]string)}
})
defer rooms.Close()

// Solicitud-respuesta tipada contra el carril serie de la entidad:
count, err := scheduler.Do(ctx, rooms, "room-42", func(st *RoomState) (int, error) {
	st.Players[s.UID()] = "ready"
	return len(st.Players), nil
})

// Mutación de disparo y olvido, Exec con retorno de error, temporizador vinculado al carril y eliminación:
_ = rooms.Post("room-42", func(st *RoomState) { st.Tick++ })
_ = rooms.Exec(ctx, "room-42", func(st *RoomState) error { return nil })
tickTimer := rooms.Every("room-42", 100*time.Millisecond, func(st *RoomState) { st.Tick++ })
defer tickTimer.Stop()
_ = rooms.Delete("room-42")
```

## 6. Llamadas entre componentes transparentes a la ubicación (`s.Call` y `s.Notify`)

`s.Call(ctx, "Service.Method", req, &resp)` de Nano funciona de forma idéntica tanto si `"Service"` vive en el mismo binario Unified como en un nodo Domain independiente dentro del clúster:

```go
func (l *Lobby) QuickMatch(ctx context.Context, s *session.Session, req *QuickMatchReq) (*QuickMatchResp, error) {
	var invResp InventoryResp
	if err := s.Call(ctx, "Inventory.CheckTicket", &TicketReq{UID: s.UID()}, &invResp); err != nil {
		return nil, err
	}
	if !invResp.Valid {
		return nil, ErrNoTicket
	}
	s.Set("ticket_id", invResp.TicketID)
	// En un nodo Domain, las mutaciones de sesión se sincronizan automáticamente con Edge al retornar QuickMatch.
	return &QuickMatchResp{Matched: true}, nil
}
```

Cómo despacha Nano `s.Call` de forma segura internamente:

1. **Componente local, carril distinto**: Nano despacha la llamada al carril del planificador del componente de destino y espera su resultado respetando la cancelación de `ctx`.
2. **Componente local, mismo carril**: Nano compara `scheduler.LaneIDFromContext(ctx)` con el ID del carril de destino. Si el invocador **ya se está ejecutando en exactamente el mismo carril serie** (por ejemplo, dos componentes de nivel predeterminado en `scheduler.Global()`), Nano ejecuta la llamada **en línea** en lugar de volver a encolarla en el carril bloqueado —evitando auto-interbloqueos automáticamente.
3. **Componente remoto (modo clúster)**: Nano selecciona un nodo Domain de destino (mediante `s.Router()` persistente, `WithRemoteServiceRoute` o balanceo de carga), reenvía la solicitud por gRPC propagando el plazo de `ctx` y decodifica la respuesta tipada o el error remoto.

### Sincronización automática de sesiones modificadas y `s.Notify`

- **Sincronización automática (*auto dirty sync*)**: Llamar a `s.Bind(uid)`, `s.Set(k, v)` o `s.Delete(k)` marca automáticamente la sesión como modificada. Cuando un manejador finaliza en un nodo Domain, el despachador del clúster llama a `s.SyncIfDirty()` para enviar automáticamente el UID actualizado y el estado clave-valor de vuelta al nodo Edge de origen. Llama a `s.Sync()` explícitamente solo si necesitas propagación inmediata a mitad del manejador antes de invocar otro servicio remoto que inspeccione ese estado.
- **Notificaciones de disparo y olvido**: Usa `s.Notify("Analytics.Track", event)` cuando no se necesite carga útil de respuesta (los errores de enrutamiento y transporte se siguen devolviendo al invocador).

Consulta [Clúster distribuido](./clustering.md) para ver particionamiento personalizado, conmutación por error y `cluster.Discovery` intercambiable.

## 7. Aspectos transversales: Middlewares, Pipelines y gestión de errores

Nano separa los hooks de entramado a nivel de transporte de la interceptación a nivel de manejador:

- **Middlewares envolventes (`nano.WithMiddleware`)**: Envuelven la ejecución del manejador local utilizando el tipo `pipeline.HandlerFunc` de 3 argumentos (`func(ctx context.Context, s *session.Session, msg *pipeline.Message) error`). Ideales para medir latencias, registro estructurado, spans de OpenTelemetry, limitación de tasa (*rate limiting*) y autorización por ruta.
- **Pipelines de mensajes (`nano.WithPipeline`)**:
  - `Inbound()`: Se ejecuta antes del despacho al manejador; devolver un error interrumpe la ejecución.
  - `Outbound()`: Se ejecuta antes de codificar los envíos salientes `Push`/`Respond`; ideal para compresión de carga útil, cifrado o contabilidad de ancho de banda.
- **Gestión centralizada de errores (`nano.WithErrorHandler`)**:

```go
nano.WithErrorHandler(func(ctx context.Context, s *session.Session, route string, err error) {
	log.Printf("route=%s sid=%d err=%v", route, s.ID(), err)
	if _, ok := session.MIDFromContext(ctx); ok {
		_ = s.Respond(ctx, &ErrorResp{Message: err.Error()})
	}
})
```

`WithErrorHandler` recibe todo error distinto de `nil` devuelto por un manejador, cualquier panic recuperado del manejador **y** cualquier error distinto de `nil` devuelto por una continuación `Result.Then` —ejecutándose siempre en el carril del planificador del manejador para que responder con `s.Respond(ctx, ...)` sea completamente seguro.

## 8. Difusión masiva (`nano.Group`) y pruebas unitarias (`nanotest`)

### Difusiones agrupadas con `nano.Group`

Utiliza `nano.Group` siempre que necesites enviar difusión (broadcast) o multidifusión (multicast) a múltiples sesiones:

- `Group.Broadcast(route, v)` serializa `v` una sola vez mediante el `codec.Codec` configurado y lo entrega a todos los miembros.
- `Group.Multicast(route, v, filter)` serializa `v` una sola vez y solo lo entrega a las sesiones para las que `filter(s)` devuelve `true`.
- En clústeres distribuidos, `Group` agrupa las sesiones de nodos Domain por nodo Edge de origen y envía una sola llamada RPC `HandleBatchPush` por cada nodo Edge en lugar de `N` llamadas individuales.
- Limpia las membresías dentro de `OnSessionClosed(s *session.Session)` (`component.SessionCloser`) para evitar referencias obsoletas.

### Pruebas unitarias rápidas y sin sockets con `nanotest`

Prueba manejadores, middlewares y flujos asíncronos de forma determinista en milisegundos utilizando el paquete `nanotest`:

```go
s, entity := nanotest.NewSession()
ctx := nanotest.NewRequestContext(s, 42, "room.join", scheduler.Global())

resp, err := room.Join(ctx, s, &JoinReq{Room: "alpha"})
// Inspecciona resp, entity.FindResponseByMID(42), entity.FindResponseByRoute("onMembers"),
// entity.Kicked(), entity.KickReason() o entity.Closed().
```
