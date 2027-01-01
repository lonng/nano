---
title: Observabilidad y operaciones
description: "Supervisa Nano en producción con hooks de métricas, sondas /healthz /readyz /stats, manifiestos de Kubernetes, cierre ordenado y pruebas E2E en contenedores."
group: production
order: 30
---

# Observabilidad y operaciones

Nano ofrece hooks de telemetría sin dependencias externas, endpoints de salud listos para Kubernetes, drenado ordenado de sesiones y una suite de pruebas E2E contenerizada con múltiples topologías para operar clústeres de videojuegos con total confianza.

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
  "serviceAddr": "gate-1:34571",
  "label": "gate-1",
  "ready": true,
  "connections": 1420,
  "activeSessions": 1420,
  "schedulerQueueDepth": 0,
  "localServices": ["gate"],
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

También puedes consultar la contrapresión global del planificador en cualquier momento con `scheduler.QueueLen()` y el recuento de conexiones activas con `service.Connections.Count()`. Los exportadores reutilizables para Prometheus y OpenTelemetry se alojan en la organización [Nano Ecosystem](https://github.com/nano-ecosystem).

## Secuencia de cierre ordenado

Cuando un proceso Nano recibe `SIGINT`, `SIGQUIT` o `SIGTERM` (o cuando se llama a `nano.Shutdown()`), `Node.Shutdown()` ejecuta una secuencia determinista de apagado:

1. Establece `ready = false` para que `/readyz` devuelva inmediatamente `503 Service Unavailable` y los balanceadores de carga dejen de enviar tráfico nuevo.
2. Ejecuta los hooks `BeforeShutdown()` y `Shutdown()` de los componentes en orden inverso al de registro.
3. Detiene las goroutines de heartbeat del clúster.
4. En los nodos Gate y Standalone, drena las sesiones activas de clientes, entrega `SessionClosed` a todos los nodos Backend visitados y cierra las conexiones de cliente.
5. Da de baja el nodo en el Coordinator (o en el backend externo `cluster.Discovery`).
6. Cierra los pools de conexiones gRPC salientes, los listeners de clientes, el servidor HTTP de sondas de salud y llama a `grpc.Server.GracefulStop()`.

## Ejemplo de despliegue en Kubernetes

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: nano-gate
spec:
  replicas: 2
  selector:
    matchLabels:
      app: nano-gate
  template:
    metadata:
      labels:
        app: nano-gate
    spec:
      terminationGracePeriodSeconds: 30
      containers:
        - name: gate
          image: ghcr.io/your-org/nano-game:latest
          args:
            - --role=gate
            - --coordinator=nano-coordinator:34567
            - --client-addr=:24590
            - --health-addr=:18081
          ports:
            - name: client
              containerPort: 24590
            - name: health
              containerPort: 18081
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
# Standalone TCP, TLS 1.2+, IPFilter, MaxConnections, HandshakeTimeout, SingleSession, híbrido TCP+WS
make e2e-standalone-tcp-tls
make e2e-standalone-hybrid

# Enrutamiento en clúster multinodo, Session.Sync, Session.Call, envío por lotes entre Gates, KeyedQueue
make e2e-cluster-minimal
make e2e-cluster-sharded
make e2e-examples-cluster

# Inyección de fallos en contenedores en vivo (docker kill, reinicio de Coordinator, SIGTERM a Gate) y pruebas de estrés/fugas con 48 clientes
make e2e-chaos
make e2e-stress
```
