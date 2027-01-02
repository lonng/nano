---
title: Observabilidad y operaciones
description: "Supervisa Nano en producción con hooks de métricas, sondas /healthz /readyz /stats, manifiestos de Kubernetes, cierre ordenado y pruebas E2E en contenedores."
group: production
order: 30
---

# Observabilidad y operaciones

Comprueba el despliegue con solicitudes reales, además de las sondas. Con Go 1.26 o posterior, Make, Docker y Compose v2, ejecuta la prueba del [ejemplo de clúster](https://github.com/nano-ecosystem/nano/tree/v0.12.0/examples/cluster) desde la raíz de una copia limpia del repositorio. Inicia Seed, Edge y un Domain de chat, prueba la comunicación y elimina el entorno de prueba. Utiliza un entorno aislado con los puertos del ejemplo libres.

```bash
make e2e-examples-cluster
```

| Estado | Capacidad y referencia |
| --- | --- |
| Integrado | [TLS de cliente](./transports_and_security.md) · [Seed / Edge / Domain](./clustering.md) · [`/readyz`](./configuration_reference.md) |
| Versión del ecosistema | [Go SDK v0.1.0](https://github.com/nano-ecosystem/nano-client-go/releases/tag/v0.1.0) |
| Requiere adaptador | [Registro externo (`cluster.Discovery`)](./clustering.md) |
| En proyecto | [Operator](https://github.com/nano-ecosystem/nano/issues/275) · [Seed HA](https://github.com/nano-ecosystem/nano/issues/277) · [KCP / QUIC](https://github.com/nano-ecosystem/nano/issues/280) |

gRPC entre nodos usa texto plano por defecto. Activa `WithClusterMTLS` en **todos** los Seed, Edge y Domain para usar TLS 1.3 mutuo en el descubrimiento de pares, los envíos inversos y las llamadas entre nodos. `WithTLS` solo protege la entrada de clientes. No combines mTLS con `WithGRPCOptions`.

Comprueba `clusterMTLS: true` en `/stats` y prueba una solicitud y un envío inverso. No se permite mezclar modos. Valida un clúster seguro aparte antes de drenar el anterior y cambiar el tráfico. Para revertir, vuelve al anterior. Para rotar certificados, distribuye ambas raíces, cambia las hojas y retira la raíz antigua. Reinicia los nodos en cada fase para renovar las conexiones.

## Salud, disponibilidad y estadísticas en tiempo real (`WithHealthAddr`)

Activa el servidor HTTP de diagnóstico integrado de Nano con `nano.WithHealthAddr(":18080")`:

| Endpoint | Propósito | Respuesta |
| --- | --- | --- |
| `GET /healthz` | Sonda de actividad (liveness) | Siempre devuelve `200 OK` (`{"status":"ok"}`) mientras el proceso está en ejecución. |
| `GET /readyz` | Sonda de disponibilidad (readiness) | Devuelve `200 OK` (`{"status":"ready"}`) una vez iniciado; cambia de inmediato a `503 Service Unavailable` (`{"status":"not_ready"}`) al invocar `Node.Shutdown()`. |
| `GET /stats` | Instantánea JSON en vivo | Objeto `cluster.StatsSnapshot` serializado para paneles, alertas y verificación de fugas. |

Ejemplo de respuesta de `/stats`:

```json
{
  "serviceAddr": "edge-1:24561",
  "label": "edge-1",
  "role": "edge",
  "ready": true,
  "connections": 1420,
  "activeSessions": 1420,
  "schedulerQueueDepth": 0,
  "localServices": ["edge"],
  "remoteServices": ["chat", "room"],
  "clusterMembers": 5
}
```

Utiliza [`nano stats`](./cli.md) (`nano stats --watch 2s` o `nano stats --json`) para consultar `/healthz`, `/readyz` y `/stats` simultáneamente en todos los nodos de tu topología `nano.yaml`.

## Integración de métricas (`WithMetrics`)

Adjunta `nano.WithMetrics(&cluster.MetricsHooks{...})` para exportar contadores e histogramas de latencia a Prometheus, OpenTelemetry o StatsD sin añadir dependencias de terceros a Nano:

```go
nano.WithMetrics(&cluster.MetricsHooks{
	ConnectionOpened: func() { activeConnsGauge.Inc() },
	ConnectionClosed: func() { activeConnsGauge.Dec() },
	HandlerCompleted: func(route string, d time.Duration, err error) {
		status := "ok"
		if err != nil {
			status = "error"
		}
		handlerLatency.WithLabelValues(route, status).Observe(d.Seconds())
	},
	RPCCallCompleted: func(route string, d time.Duration, err error) {
		rpcLatency.WithLabelValues(route).Observe(d.Seconds())
	},
})
```

También puedes consultar la contrapresión global del planificador en cualquier momento con `scheduler.QueueLen()` y el recuento de conexiones activas con `session.Connections.Count()`. Los exportadores reutilizables para Prometheus y OpenTelemetry se alojan en la organización [Nano Ecosystem](https://github.com/nano-ecosystem).

## Secuencia de cierre ordenado

Cuando un proceso Nano recibe `SIGINT`, `SIGQUIT` o `SIGTERM` (o cuando se llama a `nano.Shutdown()`), `Node.Shutdown()` ejecuta una secuencia determinista de apagado:

1. Establece `ready = false` para que `/readyz` devuelva inmediatamente `503 Service Unavailable` y los balanceadores de carga dejen de enviar tráfico nuevo.
2. Ejecuta los hooks `BeforeShutdown()` y `Shutdown()` de los componentes en orden inverso al de registro.
3. Detiene las goroutines de heartbeat del clúster.
4. En los nodos Edge y Unified, drena las sesiones activas de clientes, entrega `SessionClosed` a todos los nodos Domain visitados (activando la limpieza `component.SessionCloser` en el mismo carril) y cierra las conexiones de cliente.
5. Da de baja el nodo en el nodo Seed (o en el proveedor externo `cluster.Discovery`).
6. Cierra los pools de conexiones gRPC salientes, los listeners de clientes, el servidor HTTP de sondas de salud, llama a `grpc.Server.GracefulStop()` y drena los carriles del planificador de componentes junto con `scheduler.Close()`.

## Ejemplo de despliegue en Kubernetes

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: nano-edge
spec:
  replicas: 2
  selector:
    matchLabels:
      app: nano-edge
  template:
    metadata:
      labels:
        app: nano-edge
    spec:
      terminationGracePeriodSeconds: 30
      containers:
        - name: edge
          image: ghcr.io/your-org/nano-game:latest
          args:
            - --role=edge
            - --seed=nano-seed:24560
            - --client-addr=:24590
            - --health-addr=:28081
          ports:
            - name: client
              containerPort: 24590
            - name: health
              containerPort: 28081
          livenessProbe:
            httpGet:
              path: /healthz
              port: health
            initialDelaySeconds: 5
            periodSeconds: 10
          readinessProbe:
            httpGet:
              path: /readyz
              port: health
            initialDelaySeconds: 2
            periodSeconds: 5
```

## Pruebas E2E, caos y concurrencia en contenedores

Nano incluye un completo framework de pruebas de extremo a extremo contenerizadas en [`tests/e2e`](../../tests/e2e/README.md) con 5 topologías de Docker Compose y 4 flujos de trabajo paralelos en GitHub Actions:

```bash
# Unified TCP, TLS 1.2+, IPFilter, MaxConnections, HandshakeTimeout, SingleSession, híbrido TCP+WS
make e2e-unified-tcp-tls
make e2e-unified-hybrid

# Enrutamiento en clúster multinodo, Session.Sync, Session.Call, envío por lotes entre nodos Edge, KeyedQueue
make e2e-cluster-minimal
make e2e-cluster-sharded
make e2e-examples-cluster

# Inyección de fallos en contenedores en vivo (docker kill, reinicio de Seed, SIGTERM a Edge) y pruebas de estrés/fugas con 48 clientes
make e2e-chaos
make e2e-stress
```
