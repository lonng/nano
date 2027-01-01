---
title: Patrones de diseño
description: "Patrones arquitectónicos recomendados para construir servidores escalables, sin bloqueos y listos para producción con Nano."
group: start
order: 20
---

# Patrones de diseño

Esta guía resume los patrones arquitectónicos probados para construir servidores limpios y de alto rendimiento con Nano.

## 1. Ciclo de vida de componentes e inyección de dependencias

Organiza la lógica de dominio en componentes cohesivos (por ejemplo, `Auth`, `Lobby`, `Room`, `Inventory`). Incrusta `component.Base` y separa con claridad las fases del ciclo de vida:

- **`Init()`**: Reserva mapas internos y conecta dependencias.
- **`AfterInit()`**: Registra callbacks de `session.Lifetime.OnClosed` / `OnBound`, inicia tareas con `scheduler.NewTimer` y establece referencias cruzadas hacia otros componentes ya inicializados.
- **`BeforeShutdown()`**: Detiene temporizadores, vuelca estado pendiente y notifica a los jugadores conectados.
- **`Shutdown()`**: Cierra pools externos (bases de datos, cachés, colas).

Nano invoca `BeforeShutdown` y `Shutdown` en orden inverso al de registro, siguiendo la misma semántica que `defer` en Go.

## 2. Modelo lógico de una sola goroutine y E/S asíncrona

Por defecto, Nano ejecuta todos los manejadores de componentes y los callbacks de `scheduler.Timer` de forma secuencial en una sola goroutine principal de lógica (`scheduler.Sched`).

- **Ventaja**: El estado de dominio (mapas de jugadores, salas, estado de partidas) puede modificarse directamente dentro de manejadores y temporizadores sin mutex ni riesgo de interbloqueos (deadlocks).
- **Regla**: Nunca realices E/S bloqueante (SQL, Redis, HTTP) en la goroutine del planificador. Ejecuta el trabajo bloqueante en una goroutine auxiliar y devuelve la continuación al planificador mediante `scheduler.PushTask`:

```go
func (a *Account) LoadProfile(s *session.Session, req *LoadProfileReq) error {
	mid := s.LastMid()
	go func() {
		profile, err := a.repo.Fetch(req.UserID)
		scheduler.PushTask(func() {
			if err != nil {
				_ = s.ResponseMID(mid, &LoadProfileResp{Err: err.Error()})
				return
			}
			a.online[req.UserID] = profile
			_ = s.ResponseMID(mid, &LoadProfileResp{Profile: profile})
		})
	}()
	return nil
}
```

> [!TIP]
> Captura `mid := s.LastMid()` antes de lanzar la goroutine y responde con `s.ResponseMID(mid, ...)` para evitar que solicitudes posteriores en la misma sesión sobrescriban el ID de correlación mientras la operación asíncrona sigue en curso.

## 3. Escalado de componentes críticos con `LocalScheduler`

Cuando una única goroutine de lógica se convierte en cuello de botella de CPU (por ejemplo, cientos de salas de partida activas ejecutando física o ticks de IA), vincula un componente a un planificador asociado a la sesión mediante `component.WithSchedulerName`:

1. Registra el componente con `component.WithSchedulerName("room_sched")`.
2. Implementa `scheduler.LocalScheduler` (`Schedule(task scheduler.Task)`), habitualmente una goroutine que consume un canal de tareas con búfer.
3. Adjunta el planificador de la sala a la sesión de cada jugador al unirse: `s.Set("room_sched", roomSched)`.

Nano despacha las solicitudes de ese componente directamente al `LocalScheduler` de la sesión, habilitando paralelismo por sala mientras mantiene libre de bloqueos el estado interno de cada sala.

## 4. Serialización por clave con `scheduler.KeyedQueue[K]`

Al procesar cargas concurrentes entre goroutines o instancias de `LocalScheduler` donde las operaciones sobre la **misma clave de entidad** (como la billetera de un jugador, el banco de un gremio o el estado de una partida) deben ejecutarse estrictamente en orden FIFO, utiliza `scheduler.KeyedQueue[K comparable]`:

```go
q := scheduler.NewKeyedQueue[int64]()
defer q.Close()

err := q.Enqueue(s.UID(), func() {
	// Se ejecuta estrictamente en serie para este UID; distintos UIDs se ejecutan en paralelo.
	// Los panics se recuperan automáticamente sin bloquear el carril.
})
```

`KeyedQueue` ofrece cancelación consciente del contexto (`EnqueueContext`), aislamiento de panics y liberación automática de carriles inactivos.

## 5. Aspectos transversales: Middlewares frente a Pipelines

Nano proporciona dos capas complementarias de interceptación:

- **Middlewares envolventes (`nano.WithMiddleware`)**: Envuelven la ejecución local del manejador (`func(next pipeline.HandlerFunc) pipeline.HandlerFunc`). Ideales para medir latencias, registro estructurado, trazas distribuidas, enriquecimiento de errores ante panics y autorización por ruta.
- **Pipelines de mensajes (`nano.WithPipeline`)**:
  - `Inbound()`: Se ejecuta antes del despacho al manejador; devolver un error interrumpe la ejecución.
  - `Outbound()`: Se ejecuta antes de codificar los envíos salientes `Push`/`Response`; ideal para compresión de carga útil, cifrado o contabilidad de ancho de banda.
- **Gestión centralizada de errores (`nano.WithErrorHandler`)**: Recibe todo error distinto de `nil` devuelto por un manejador **y** cualquier panic recuperado, ejecutándose en la goroutine del planificador del manejador para que puedas enviar de forma segura una respuesta de error uniforme mediante `s.Response`.

## 6. Difusión masiva con `nano.Group`

Utiliza `nano.Group` siempre que necesites enviar difusión (broadcast) o multidifusión (multicast) a múltiples sesiones:

- `Group.Broadcast(route, v)` serializa `v` una sola vez y lo entrega a todos los miembros.
- `Group.Multicast(route, v, filter)` serializa `v` una sola vez y solo lo entrega a las sesiones para las que `filter(s)` devuelve `true`.
- En clústeres distribuidos, `Group` agrupa las sesiones de nodos Domain por nodo Edge de origen y envía una sola llamada RPC `HandleBatchPush` por cada nodo Edge en lugar de `N` llamadas individuales.
- Llama siempre a `group.Leave(s)` dentro de `session.Lifetime.OnClosed` para evitar referencias obsoletas.

## 7. Propiedad distribuida de sesiones y llamadas de clúster

En clústeres multinodo:

- Llama a `s.Sync()` en un nodo Domain después de ejecutar `s.Bind(uid)` o actualizar claves KV de sesión que deban persistirse en el nodo Edge de origen.
- Usa `s.Call(ctx, "Service.Method", req, &resp)` para llamadas RPC síncronas en el ámbito de la sesión con respuestas tipadas y propagación de errores remotos.
- Usa `s.RPC("Service.Method", payload)` para notificaciones de disparo y olvido en el ámbito de la sesión (los errores de enrutamiento y transporte se devuelven al invocador).
- Consulta [Clúster distribuido](./clustering.md) para ver particionamiento (sharding), conmutación por error y descubrimiento de servicios intercambiable.
