---
title: Clúster distribuido
description: "Escala Nano con la Unified Node Architecture mediante nodos Unified, Seed, Edge y Domain con enrutamiento gRPC, Session.Call, Session.Sync, particionamiento personalizado y Discovery intercambiable."
group: production
order: 10
---

# Clúster distribuido y Unified Node Architecture

Nano implementa una **Unified Node Architecture**: cada proceso ejecuta el mismo entorno de ejecución `cluster.Node`, y tu lógica de negocio se escribe una sola vez como tipos estándar `component.Component`. Comienza ejecutando todos los roles dentro de un único proceso **Unified** sin sobrecarga RPC y, cuando necesites crecer, divide horizontalmente en nodos **Seed**, **Edge** y **Domain** sobre gRPC sin reescribir ni un solo manejador.

![Unified Node Architecture de Nano](../../media/architecture.svg)

## Roles de nodo

| Rol | Configuración | Responsabilidad |
| --- | --- | --- |
| **Unified** | `nano.Listen(addr, nano.WithRegistry(...))` / `nano.WithComponent(...)` (o añade `nano.WithSeed()` + `nano.WithClientAddr(...)` para escalado elástico) | Ejecuta la entrada de clientes y todos los componentes de dominio dentro de un solo proceso. En el modo predeterminado, no se inicia ningún servidor gRPC y `s.Call` despacha localmente al carril del planificador del componente de destino sin sobrecarga RPC. |
| **Seed** | `nano.WithSeed()` | Plano de control de clúster integrado: mantiene la membresía del clúster, difunde actualizaciones `NewMember` / `DelMember`, supervisa los heartbeats de los pares (expulsión tras `4 * Heartbeat`, hook opcional `nano.WithOnMemberRemoved`) y autorrecupera los pares tras un reinicio del Seed. No transporta tráfico de negocio y puede sustituirse por completo mediante `nano.WithDiscovery`. |
| **Edge** | `nano.WithSeedAddr(seed)` (o `nano.WithDiscovery`) + `nano.WithClientAddr(addr)` | Entrada de transporte con estado orientada a clientes que termina conexiones TCP, TLS, WebSocket, WSS, híbridas o `cluster.Transport` personalizadas. Gestiona handshakes y heartbeats, asigna IDs de sesión Snowflake, reenvía rutas remotas por gRPC y distribuye difusiones `HandleBatchPush`. |
| **Domain** | `nano.WithSeedAddr(seed)` (o `nano.WithDiscovery`) + `nano.WithRegistry(...)` / `nano.WithComponent(...)` (sin `ClientAddr`) | Nodo interno del clúster que aloja componentes de dominio con o sin estado (`Room`, `Match`, `Inventory`, `Chat`) que responden, envían eventos push y colaboran de forma transparente a través de los nodos Edge de origen. |

> [!IMPORTANT]
> Al ejecutar múltiples nodos Edge, asigna a cada Edge un ID de nodo Snowflake único mediante `nano.WithNodeID(id)` para garantizar IDs de sesión globalmente únicos en todo el clúster.

## Topologías de despliegue admitidas

1. **Unified (pila completa en un solo proceso)**: Un único proceso atiende tanto las conexiones de clientes como todos los componentes de dominio sin sobrecarga de gRPC. Ideal para desarrollo local, juegos independientes o despliegues particionados de un reino por proceso.
2. **Elastic Unified (inicio en un solo proceso, listo para escalar)**: Combina `nano.WithSeed()` + `nano.WithClientAddr(addr)` + `nano.WithRegistry(...)` (o `nano.WithComponent(...)`) en un solo proceso. Ejecuta inicialmente un único binario y acopla después nodos `Edge` o `Domain` adicionales apuntando a su `ServiceAddr` en cuanto crezca el tráfico.
3. **Seed Cluster (clúster de tres capas sin dependencias externas)**: Plano de control `Seed` dedicado + entrada `Edge` escalada horizontalmente + nodos `Domain` particionados horizontalmente que se comunican directamente sobre una malla gRPC.
4. **Discovery Mesh (clúster nativo en la nube / sin Seed)**: Omite por completo el nodo `Seed` integrado y configura `nano.WithDiscovery(d)` (etcd, Consul, NATS o endpoints de Kubernetes) en todos los nodos `Edge` y `Domain`.

## Configuración mínima de clúster

> [!TIP]
> Puedes generar la estructura completa de un clúster Seed + Edge + Room con `nano.yaml` y Docker Compose mediante [`nano init --template cluster`](./cli.md) y ejecutar todos los nodos localmente con `nano dev`.

```go
// 1. Nodo Seed
nano.Listen("seed:24560",
	nano.WithSeed(),
	nano.WithLabel("seed"),
	nano.WithHealthAddr(":28080"),
)

// 2. Nodo Domain (aloja el componente "room")
nano.Listen("room-1:24562",
	nano.WithSeedAddr("seed:24560", 500*time.Millisecond),
	nano.WithLabel("room-1"),
	nano.WithComponent(&Room{}),
	nano.WithHealthAddr(":28082"),
)

// 3. Nodo Edge (termina conexiones de clientes en :24590)
nano.Listen("edge-1:24561",
	nano.WithSeedAddr("seed:24560", 500*time.Millisecond),
	nano.WithClientAddr(":24590"),
	nano.WithHybridTransport(),
	nano.WithNodeID(1),
	nano.WithLabel("edge-1"),
	nano.WithRegistry(edgeRegistry),
	nano.WithHealthAddr(":28081"),
)
```

## Espejo auténtico de sesión y `Session.Sync()` automático

Cuando un nodo Edge reenvía una solicitud o notificación de cliente a un nodo Domain, Nano refleja la identidad auténtica del cliente en el `*session.Session` del nodo Domain:

- `s.ID()` coincide con el ID de sesión Snowflake del nodo Edge.
- `s.UID()` refleja el ID de usuario vinculado.
- `s.RemoteAddr()` devuelve la dirección de red real del cliente (no `0.0.0.0:0`).

Cada vez que un manejador de un nodo Domain vincula un UID (`s.Bind(uid)`) o actualiza el estado clave-valor de la sesión (`s.Set`, `s.Delete`, `s.Restore`, `s.Clear`), la sesión se marca como modificada (*dirty*) y Nano invoca automáticamente **`s.SyncIfDirty()`** al finalizar el manejador para persistir esos cambios de vuelta en el nodo Edge de origen. Solo necesitas llamar manualmente a **`s.Sync()`** si deseas sincronizar cambios de inmediato a mitad del manejador (por ejemplo, antes de una llamada aguas abajo) o desde un temporizador o callback asíncrono:

```go
func (r *Room) Join(ctx context.Context, s *session.Session, req *JoinReq) (*JoinResp, error) {
	if err := s.Bind(req.UID); err != nil {
		return nil, err
	}
	s.Set("room", req.Room)
	// Nano invoca s.SyncIfDirty() automáticamente cuando termina este manejador.
	return &JoinResp{UID: s.UID()}, nil
}
```

El espejo del Domain comienza con la identidad, no con una copia de las claves del Edge. Sync compara los valores JSON con la última confirmación del espejo y envía solo los cambios y eliminaciones explícitas. Un null no elimina la clave. Clear solo elimina claves sincronizadas por ese espejo; UID 0 no desvincula al Edge. Por clave gana la última actualización aplicada, sin transacciones entre claves. Reintenta si falla o se solapa una sincronización. Guarda aparte las salas y los datos de recuperación.

**Actualización gradual:** actualiza todos los Edge antes que los Domain; revierte primero los Domain. Los Domain antiguos aún envían instantáneas completas. Los nuevos devuelven un error si un Edge antiguo no confirma los cambios.

## Llamadas y notificaciones transparentes a la ubicación: `Session.Call` frente a `Session.Notify`

Todas las llamadas entre servicios en Nano permanecen vinculadas a un `*session.Session`, conservando la propiedad del usuario, la afinidad de enrutamiento y la limpieza del ciclo de vida —tanto si el componente de destino se ejecuta en el mismo proceso como en un nodo Domain remoto:

### Solicitud-respuesta síncrona (`s.Call`)

Utiliza `s.Call(ctx, route, req, &resp)` cuando necesites una respuesta tipada o un error estructurado desde otro componente (en proceso Unified, Edge -> Domain o Domain -> Domain):

- **Destino local**: Despacha al carril del planificador configurado del componente de destino (ejecutándose en línea si ya está en el mismo carril para evitar auto-interbloqueos), conservando exactamente el mismo aislamiento serie que las llamadas remotas.
- **Destino remoto**: Reenvía sobre gRPC anclado a la identidad de esta sesión, su UID vinculado y su enrutador persistente.

```go
var resp ComputeResp
err := s.Call(ctx, "room.Compute", &ComputeReq{Text: "ping"}, &resp)
if err != nil {
	return err // expone errores de enrutamiento, timeouts RPC y errores del manejador remoto
}
```

### Notificación de disparo y olvido (`s.Notify`)

Utiliza `s.Notify(route, payload)` para notificaciones asíncronas que no devuelven una carga útil de respuesta. Los errores de enrutamiento y transporte se devuelven directamente al invocador:

```go
if err := s.Notify("audit.RecordLogin", &LoginEvent{UID: s.UID()}); err != nil {
	log.Printf("audit notify failed: %v", err)
}
```

Todas las llamadas gRPC entre nodos respetan el tiempo límite configurado mediante `nano.WithRPCTimeout` (`10s` por defecto).

## Enrutamiento persistente y particionamiento personalizado

Una vez que una sesión se comunica con una instancia de Domain para un nombre de servicio determinado, Nano registra esa asociación en `s.Router()` para que las solicitudes posteriores sigan dirigiéndose a la misma instancia con estado.

Para implementar un particionamiento (sharding) determinista —por ejemplo, distribuyendo por `s.UID()` o por ID de partida entre varios fragmentos `room`—, registra `nano.WithRemoteServiceRoute`:

```go
nano.WithRemoteServiceRoute(func(
	service string,
	s *session.Session,
	members []*clusterpb.MemberInfo,
) *clusterpb.MemberInfo {
	if len(members) == 0 {
		return nil
	}
	sorted := append([]*clusterpb.MemberInfo(nil), members...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].ServiceAddr < sorted[j].ServiceAddr
	})
	key := s.UID()
	if key <= 0 {
		key = s.ID()
	}
	return sorted[key%int64(len(sorted))]
})
```

Para migrar una sesión activa a otro fragmento (por ejemplo, al cambiar de sala), elimina su entrada persistente con `s.Router().Delete("room")`.

## Difusión por lotes entre nodos Edge

Cuando un componente Domain llama a `group.Broadcast(route, v)` o `group.Multicast(route, v, filter)`:

1. Nano serializa `v` una sola vez.
2. Las sesiones se agrupan según su `edgeAddr` de origen (`session.BatchPusher`).
3. Nano envía **una única llamada gRPC `HandleBatchPush` por cada nodo Edge** en lugar de una llamada RPC por jugador, reduciendo drásticamente el tráfico interno durante difusiones masivas en salas o mundos grandes.

## Recuperación ante fallos y limpieza ordenada

- **Conmutación por error ante caída de un nodo Domain**: Cuando un nodo Domain deja de enviar heartbeats durante `4 * Heartbeat`, el nodo Seed lo expulsa (invocando cualquier hook configurado mediante `nano.WithOnMemberRemoved`) y difunde `DelMember` a todos los pares. Cada Edge invalida automáticamente las asociaciones persistentes obsoletas en `s.Router()` que apunten a la dirección caída, permitiendo que las sesiones activas se reenruten de forma transparente a los nodos Domain operativos.
- **Autorrecuperación ante reinicio del Seed**: Los nodos Edge y Domain existentes siguen enviando heartbeats periódicos y se registran automáticamente de nuevo cuando el nodo Seed se reinicia, sin cortar las conexiones activas de los clientes.
- **Propagación en cascada de `SessionClosed` y limpieza en el mismo carril**: Cuando un cliente se desconecta —o cuando un Edge recibe `SIGTERM` y ejecuta `Node.Shutdown()`—, Nano entrega `SessionClosed` únicamente a los nodos Domain visitados por esa sesión, y los nodos Domain propagan `SessionClosed` a cualquier par aguas abajo en `s.Router()`, garantizando cero fugas de sesiones en cadenas de llamadas de varios saltos. En cada nodo, los componentes que implementan `component.SessionCloser` reciben `OnSessionClosed(s *session.Session)` exactamente en el mismo carril serie del planificador que sus manejadores de mensajes, permitiendo una limpieza de estado por sesión libre de condiciones de carrera.

## Descubrimiento de servicios intercambiable (`cluster.Discovery`)

Para sustituir el nodo Seed integrado de Nano por un registro externo como etcd, Consul, NATS o endpoints de Kubernetes, implementa `cluster.Discovery` y pásalo con `nano.WithDiscovery(d)`:

```go
type Discovery interface {
	Register(ctx context.Context, self *clusterpb.MemberInfo) ([]*clusterpb.MemberInfo, error)
	Unregister(ctx context.Context, serviceAddr string) error
	Watch(onAdd func(*clusterpb.MemberInfo), onRemove func(serviceAddr string))
	Close() error
}
```

Cuando se configura `WithDiscovery`, los nodos se registran directamente en tu implementación de descubrimiento y reaccionan dinámicamente a los callbacks `onAdd` y `onRemove` con invalidación automática de rutas persistentes.

Los plugins oficiales y comunitarios de descubrimiento de terceros (etcd, Consul, NATS, Kubernetes) se alojan en la organización [Nano Ecosystem](https://github.com/nano-ecosystem) para mantener el núcleo `nano-ecosystem/nano` libre de dependencias de registros externos.
