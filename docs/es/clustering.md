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
| **Unified** | `nano.Listen(addr, nano.WithComponents(...))` (o añade `nano.WithSeed()` + `nano.WithClientAddr(...)` para escalado elástico) | Ejecuta la entrada de clientes y todos los componentes de dominio dentro de un solo proceso. En el modo predeterminado, no se inicia ningún servidor gRPC y las llamadas se despachan localmente sin sobrecarga de serialización. |
| **Seed** | `nano.WithSeed()` | Plano de control de clúster integrado: mantiene la membresía del clúster, difunde actualizaciones `NewMember` / `DelMember`, supervisa los heartbeats de los pares (expulsión tras `4 * Heartbeat`) y autorrecupera los pares tras un reinicio del Seed. No transporta tráfico de negocio y puede sustituirse por completo mediante `nano.WithDiscovery`. |
| **Edge** | `nano.WithSeedAddr(seed)` (o `nano.WithDiscovery`) + `nano.WithClientAddr(addr)` | Entrada de transporte con estado orientada a clientes que termina conexiones TCP, TLS, WebSocket, WSS, híbridas o `cluster.Transport` personalizadas. Gestiona handshakes y heartbeats, asigna IDs de sesión Snowflake, reenvía rutas remotas por gRPC y distribuye difusiones `HandleBatchPush`. |
| **Domain** | `nano.WithSeedAddr(seed)` (o `nano.WithDiscovery`) + `nano.WithComponents(...)` (sin `ClientAddr`) | Nodo interno del clúster que aloja componentes de dominio con o sin estado (`Room`, `Match`, `Inventory`, `Chat`) que responden, envían eventos push y colaboran de forma transparente a través de los nodos Edge de origen. |

> [!IMPORTANT]
> Al ejecutar múltiples nodos Edge, asigna a cada Edge un ID de nodo Snowflake único mediante `nano.WithNodeID(id)` para garantizar IDs de sesión globalmente únicos en todo el clúster.

## Topologías de despliegue admitidas

1. **Unified (pila completa en un solo proceso)**: Un único proceso atiende tanto las conexiones de clientes como todos los componentes de dominio sin sobrecarga de gRPC. Ideal para desarrollo local, juegos independientes o despliegues particionados de un reino por proceso.
2. **Elastic Unified (inicio en un solo proceso, listo para escalar)**: Combina `nano.WithSeed()` + `nano.WithClientAddr(addr)` + `nano.WithComponents(...)` en un solo proceso. Ejecuta inicialmente un único binario y acopla después nodos `Edge` o `Domain` adicionales apuntando a su `ServiceAddr` en cuanto crezca el tráfico.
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
	nano.WithComponents(roomComponents),
	nano.WithHealthAddr(":28082"),
)

// 3. Nodo Edge (termina conexiones de clientes en :24590)
nano.Listen("edge-1:24561",
	nano.WithSeedAddr("seed:24560", 500*time.Millisecond),
	nano.WithClientAddr(":24590"),
	nano.WithHybridTransport(true),
	nano.WithNodeID(1),
	nano.WithLabel("edge-1"),
	nano.WithComponents(edgeComponents),
	nano.WithHealthAddr(":28081"),
)
```

## Espejo auténtico de sesión y `Session.Sync()`

Cuando un nodo Edge reenvía una solicitud o notificación de cliente a un nodo Domain, Nano refleja la identidad auténtica del cliente en el `*session.Session` del nodo Domain:

- `s.ID()` coincide con el ID de sesión Snowflake del nodo Edge.
- `s.UID()` refleja el ID de usuario vinculado.
- `s.RemoteAddr()` devuelve la dirección de red real del cliente (no `0.0.0.0:0`).

Si un nodo Domain vincula un UID (`s.Bind(uid)`) o actualiza estado clave-valor en la sesión (`s.Set("tier", "vip")`) que debe persistirse de vuelta en el nodo Edge de origen, llama a **`s.Sync()`**:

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

Utiliza `s.Call(ctx, route, req, &resp)` cuando necesites una respuesta tipada o un error remoto estructurado desde otro servicio (Edge -> Domain o Domain -> Domain):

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

- **Conmutación por error ante caída de un nodo Domain**: Cuando un nodo Domain deja de enviar heartbeats durante `4 * Heartbeat`, el nodo Seed lo expulsa y difunde `DelMember` a todos los pares. Cada Edge invalida automáticamente las asociaciones persistentes obsoletas en `s.Router()` que apunten a la dirección caída, permitiendo que las sesiones activas se reenruten de forma transparente a los nodos Domain operativos.
- **Autorrecuperación ante reinicio del Seed**: Los nodos Edge y Domain existentes siguen enviando heartbeats periódicos y se registran automáticamente de nuevo cuando el nodo Seed se reinicia, sin cortar las conexiones activas de los clientes.
- **Propagación en cascada de `SessionClosed`**: Cuando un cliente se desconecta —o cuando un Edge recibe `SIGTERM` y ejecuta `Node.Shutdown()`—, Nano entrega `SessionClosed` únicamente a los nodos Domain visitados por esa sesión, y los nodos Domain propagan `SessionClosed` a cualquier par aguas abajo en `s.Router()`, garantizando cero fugas de sesiones en cadenas de llamadas de varios saltos.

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
