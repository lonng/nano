---
title: Clúster distribuido
description: "Escala Nano horizontalmente con nodos Coordinator, Gate y Backend mediante enrutamiento gRPC, Session.Call, Session.Sync, particionamiento personalizado y descubrimiento de servicios intercambiable."
group: production
order: 10
---

# Clúster distribuido

Nano escala desde un único servidor independiente hasta un clúster distribuido multinodo sin necesidad de reescribir los manejadores de componentes. Las conexiones de los clientes terminan en los nodos **Gate**, mientras que la lógica del juego y los servicios de dominio se ejecutan en nodos **Backend** escalables horizontalmente conectados por gRPC.

![Arquitectura de Nano](../../media/architecture.svg)

## Roles de nodo

| Rol | Configuración | Responsabilidad |
| --- | --- | --- |
| **Coordinator** | `nano.WithCoordinator()` | Mantiene la membresía del clúster, difunde actualizaciones `NewMember` / `DelMember`, supervisa los heartbeats de los pares (expulsión tras `4 * Heartbeat`) y vuelve a registrar automáticamente a los nodos tras un reinicio del Coordinator. |
| **Gate** | `nano.WithAdvertiseAddr(coordinator)` + `nano.WithClientAddr(addr)` | Termina conexiones TCP, TLS, WebSocket o híbridas de clientes, gestiona handshakes y heartbeats, asigna IDs de sesión Snowflake y reenvía rutas remotas a los nodos Backend por gRPC. |
| **Backend** | `nano.WithAdvertiseAddr(coordinator)` (sin `ClientAddr`) | Aloja componentes de dominio con o sin estado (`Room`, `Match`, `Inventory`, `Chat`) y responde o envía eventos push a los clientes de forma transparente a través del nodo Gate de origen. |

> [!IMPORTANT]
> Al ejecutar múltiples nodos Gate, asigna a cada Gate un ID de nodo Snowflake único mediante `nano.WithNodeID(id)` para garantizar IDs de sesión globalmente únicos en todo el clúster.

## Configuración mínima de clúster

> [!TIP]
> Puedes generar la estructura completa de un clúster Coordinator + Gate + Room con `nano.yaml` y Docker Compose mediante [`nano init --template cluster`](./cli.md) y ejecutar todos los nodos localmente con `nano dev`.

```go
// 1. Nodo Coordinator
nano.Listen("coordinator:34567",
	nano.WithCoordinator(),
	nano.WithLabel("coordinator"),
	nano.WithHealthAddr(":18080"),
)

// 2. Nodo Backend (aloja el componente "room")
nano.Listen("room-1:34580",
	nano.WithAdvertiseAddr("coordinator:34567", 500*time.Millisecond),
	nano.WithLabel("room-1"),
	nano.WithComponents(roomComponents),
	nano.WithHealthAddr(":18082"),
)

// 3. Nodo Gate (termina conexiones de clientes en :24590)
nano.Listen("gate-1:34570",
	nano.WithAdvertiseAddr("coordinator:34567", 500*time.Millisecond),
	nano.WithClientAddr(":24590"),
	nano.WithHybridTransport(true),
	nano.WithNodeID(11),
	nano.WithLabel("gate-1"),
	nano.WithComponents(gateComponents),
	nano.WithHealthAddr(":18081"),
)
```

## Espejo auténtico de sesión y `Session.Sync()`

Cuando un nodo Gate reenvía una solicitud o notificación de cliente a un nodo Backend, Nano refleja la identidad auténtica del cliente en el `*session.Session` del backend:

- `s.ID()` coincide con el ID de sesión Snowflake del Gate.
- `s.UID()` refleja el ID de usuario vinculado.
- `s.RemoteAddr()` devuelve la dirección de red real del cliente (no `0.0.0.0:0`).

Si un nodo Backend vincula un UID (`s.Bind(uid)`) o actualiza estado clave-valor en la sesión (`s.Set("tier", "vip")`) que debe persistirse de vuelta en el nodo Gate de origen, llama a **`s.Sync()`**:

```go
func (r *Room) Join(s *session.Session, req *JoinReq) error {
	if err := s.Bind(req.UID); err != nil {
		return err
	}
	s.Set("room", req.Room)
	if err := s.Sync(); err != nil {
		return err
	}
	return s.Response(&JoinResp{UID: s.UID()})
}
```

## RPC entre servicios en el ámbito de la sesión: `Session.Call` frente a `Session.RPC`

Todas las llamadas entre nodos en Nano permanecen vinculadas a un `*session.Session`, conservando la propiedad del usuario, la afinidad de enrutamiento y la limpieza del ciclo de vida:

### Solicitud-respuesta síncrona (`s.Call`)

Utiliza `s.Call(ctx, route, req, &resp)` cuando necesites una respuesta tipada o un error remoto estructurado desde otro servicio (Gate -> Backend o Backend -> Backend):

```go
var resp ComputeResp
err := s.Call(ctx, "room.Compute", &ComputeReq{Text: "ping"}, &resp)
if err != nil {
	return err // expone errores de enrutamiento, timeouts RPC y errores del manejador remoto
}
```

### Notificación de disparo y olvido (`s.RPC`)

Utiliza `s.RPC(route, payload)` para notificaciones asíncronas que no devuelven una carga útil de respuesta. Los errores de enrutamiento y transporte se devuelven directamente al invocador:

```go
if err := s.RPC("audit.RecordLogin", &LoginEvent{UID: s.UID()}); err != nil {
	log.Printf("audit RPC failed: %v", err)
}
```

Todas las llamadas gRPC entre nodos respetan el tiempo límite configurado mediante `nano.WithRPCTimeout` (`10s` por defecto).

## Enrutamiento persistente y particionamiento personalizado

Una vez que una sesión se comunica con una instancia de Backend para un nombre de servicio determinado, Nano registra esa asociación en `s.Router()` para que las solicitudes posteriores sigan dirigiéndose a la misma instancia con estado.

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

## Difusión por lotes entre nodos Gate

Cuando un componente Backend llama a `group.Broadcast(route, v)` o `group.Multicast(route, v, filter)`:

1. Nano serializa `v` una sola vez.
2. Las sesiones se agrupan según su `gateAddr` de origen (`session.BatchPusher`).
3. Nano envía **una única llamada gRPC `HandleBatchPush` por cada nodo Gate** en lugar de una llamada RPC por jugador, reduciendo drásticamente el tráfico interno durante difusiones masivas en salas o mundos grandes.

## Recuperación ante fallos y limpieza ordenada

- **Conmutación por error ante caída de un Backend**: Cuando un Backend deja de enviar heartbeats durante `4 * Heartbeat`, el Coordinator lo expulsa y difunde `DelMember` a todos los pares. Cada Gate invalida automáticamente las asociaciones persistentes obsoletas en `s.Router()` que apunten a la dirección caída, permitiendo que las sesiones activas se reenruten de forma transparente a los Backends operativos.
- **Autorrecuperación ante reinicio del Coordinator**: Los nodos Gate y Backend existentes siguen enviando heartbeats periódicos y se registran automáticamente de nuevo cuando el Coordinator se reinicia, sin cortar las conexiones activas de los clientes.
- **Propagación en cascada de `SessionClosed`**: Cuando un cliente se desconecta —o cuando un Gate recibe `SIGTERM` y ejecuta `Node.Shutdown()`—, Nano entrega `SessionClosed` únicamente a los nodos Backend visitados por esa sesión, y los Backends propagan `SessionClosed` a cualquier par aguas abajo en `s.Router()`, garantizando cero fugas de sesiones en cadenas de llamadas de varios saltos.

## Descubrimiento de servicios intercambiable (`cluster.Discovery`)

Para sustituir el nodo Coordinator integrado de Nano por un registro externo como etcd, Consul, NATS o endpoints de Kubernetes, implementa `cluster.Discovery` y pásalo con `nano.WithDiscovery(d)`:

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
