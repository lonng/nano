---
title: Transportes y seguridad
description: "Configura TCP, TCP TLS 1.2+ nativo, WebSocket/WSS, multiplexación híbrida en un solo puerto, transportes personalizados KCP/QUIC y gobernanza de conexiones."
group: production
order: 20
---

# Transportes y seguridad

Nano desacopla los listeners de transporte de cliente de su entramado binario de paquetes y de su entorno de ejecución de componentes, permitiéndote atender clientes nativos TCP móviles o de escritorio, clientes WebSocket en navegador y transportes de flujo personalizados con exactamente los mismos manejadores en Go.

## Transportes de cliente compatibles

| Modo | Configuración | Caso de uso |
| --- | --- | --- |
| **TCP puro** (predeterminado) | Predeterminado (omite `WithWebSocket` / `WithHybridTransport`) | Clientes nativos móviles, de escritorio y juegos en Unity/Unreal. |
| **TCP nativo + TLS 1.2+** | `nano.WithTLS(cert, key)` | Conexiones TCP cifradas que exigen TLS 1.2 como mínimo sin necesidad de un proxy sidecar. |
| **WebSocket (WS / WSS)** | `nano.WithWebSocket()` + `nano.WithWSPath("/nano")` (+ `nano.WithTLS` para WSS) | Navegadores, HTML5, Cocos Creator y miniaplicaciones. |
| **Híbrido TCP + WS en un solo puerto** | `nano.WithHybridTransport()` + `nano.WithWSPath("/nano")` | Atiende simultáneamente clientes TCP puro y WebSocket en un único puerto de escucha. |
| **`cluster.Transport` intercambiable** | `nano.WithTransport(t)` | Transportes de flujo personalizados como KCP, QUIC o sockets de dominio Unix. |

### Híbrido TCP + WebSocket en un solo puerto

Cuando se activa `nano.WithHybridTransport()`, Nano inspecciona los primeros bytes de cada conexión entrante:

- Las conexiones que comienzan con una solicitud HTTP de actualización (`GET `) se redirigen automáticamente al actualizador WebSocket configurado en `WithWSPath`.
- El resto de las conexiones son procesadas directamente por el decodificador de paquetes TCP puro.

```go
nano.Listen(":24590",
	nano.WithHybridTransport(),
	nano.WithWSPath("/nano"),
	nano.WithCheckOrigin(func(r *http.Request) bool {
		return r.Header.Get("Origin") == "https://game.example.com"
	}),
	nano.WithRegistry(registry),
)
```

### TCP TLS nativo y WSS

Pasa `nano.WithTLS(certFile, keyFile)` para habilitar TLS 1.2+ tanto en listeners TCP puros como en listeners WebSocket (`wss://`):

```go
nano.Listen(":3251",
	nano.WithTLS("/etc/certs/server.crt", "/etc/certs/server.key"),
	nano.WithRegistry(registry),
)
```

### Transportes personalizados intercambiables (KCP / QUIC / sockets Unix)

Implementa la interfaz `cluster.Transport` (o envuelve una función con `cluster.TransportFunc`) para inyectar cualquier transporte compatible con `net.Listener`:

```go
nano.Listen(":3250",
	nano.WithTransport(cluster.TransportFunc(func(addr string) (net.Listener, error) {
		return kcp.ListenWithOptions(addr, nil, 10, 3)
	})),
	nano.WithRegistry(registry),
)
```

Hoy KCP y QUIC requieren adaptadores propios. Los [perfiles oficiales](https://github.com/nano-ecosystem/nano/issues/280) están previstos, no incluidos.

## Gobernanza de conexiones y protección contra abusos

Los nodos Edge y Unified expuestos a redes públicas deben activar las protecciones integradas de transporte de Nano:

```go
nano.Listen(":3250",
	nano.WithMaxConnections(20000),
	nano.WithHandshakeTimeout(5*time.Second),
	nano.WithHeartbeatInterval(15*time.Second),
	nano.WithIPFilter(func(addr net.Addr) bool {
		return !blocklist.Contains(addr)
	}),
	nano.WithSingleSession("duplicate login"),
	nano.WithWriteBacklog(128),
	nano.WithWriteFlushInterval(10*time.Millisecond),
	nano.WithRegistry(registry),
)
```

### Resumen del comportamiento de las protecciones

- **`WithMaxConnections(n)`**: Contabiliza las conexiones activas mediante `session.Connections`. Las conexiones que superan `n` se cierran de inmediato antes de reservar una sesión, y el contador se decrementa con precisión al desconectarse.
- **`WithHandshakeTimeout(d)`**: Aplica un tiempo límite de lectura a las conexiones recién aceptadas hasta que llega `HandshakeAck`, evitando ataques slowloris y el agotamiento por sockets inactivos.
- **`WithIPFilter(fn)`**: Se ejecuta inmediatamente tras `Accept()`; devolver `false` cierra el socket antes de incrementar las métricas de conexión o crear una sesión.
- **`nano.WithTrustedWebSocketProxies(netip.MustParsePrefix("192.0.2.10/32"))`**: Para WS, WSS y WebSocket híbrido, incluye solo proxies que añadan la IP real del par o reemplacen las cabeceras no fiables. Solo si el par directo es de confianza se lee `X-Forwarded-For` de derecha a izquierda (hasta 32 saltos). `WithIPFilter` y `Session.RemoteAddr()` reciben la primera IP no fiable con puerto 0. Por defecto, ante un salto inválido o sin cliente identificable se usa el par directo. TCP puro no usa cabeceras.
- **Validación de tramas**: Los paquetes entrantes con tipos no válidos (`< 0x01` o `> 0x05`) o con longitudes declaradas mayores que `framing.MaxPacketSize` (64 KiB, `internal/framing`) desconectan de inmediato al cliente infractor.
- **`WithWriteBacklog(n)`**: Acota la cola de envío saliente de cada sesión (`16` por defecto). Los consumidores lentos fallan rápidamente con `cluster.ErrSendBufferFull` en lugar de consumir memoria de forma ilimitada.
- **`WithWriteFlushInterval(d)`**: Agrupa (coalesce) las escrituras TCP salientes por sesión y las vacía cada `d` (o inmediatamente cuando los bytes en búfer alcanzan 64 KiB), reduciendo la sobrecarga de llamadas al sistema en escenarios de alta difusión masiva.

## Autenticación en el handshake y control de versiones

Utiliza `nano.WithHandshakeHandler` para inspeccionar el JSON de handshake del cliente, exigir versiones mínimas de cliente y devolver metadatos del servidor bajo el campo `"user"`:

```go
nano.WithHandshakeHandler(func(s *session.Session, raw []byte) (any, error) {
	var req struct {
		Sys struct {
			Version string `json:"version"`
		} `json:"sys"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, err // envía el código 500
	}
	if req.Sys.Version < "1.2.0" {
		return nil, &cluster.HandshakeError{
			Code:    cluster.HandshakeCodeOldClient, // envía el código 501
			Message: "please update your client to 1.2.0+",
		}
	}
	return map[string]any{"serverVersion": "0.12.0"}, nil
})
```

## Control de sesión única y expulsión iniciada por el servidor

- **Expulsión automática por inicio de sesión duplicado**: Activa `nano.WithSingleSession("duplicate login")` para que, al vincular un UID que ya está conectado en el nodo, se expulsen automáticamente las sesiones anteriores con una trama `packet.Kick` a nivel de protocolo (`{"reason":"duplicate login"}`).
- **Expulsión manual**: Llama a `s.Kick("maintenance")` sobre una sesión concreta, o utiliza `node.SessionsByUID(uid)` y `node.KickByUID(uid, "account suspended")` en un nodo Edge o Unified.
- gRPC entre nodos usa texto plano por defecto. Activa `WithClusterMTLS` en **todos** los Seed, Edge y Domain para usar TLS 1.3 mutuo en el descubrimiento de pares, los envíos inversos y las llamadas entre nodos. `WithTLS` solo protege la entrada de clientes. No combines mTLS con `WithGRPCOptions`.

### gRPC mTLS (v0.13+)

Usa una CA exclusiva y una clave y cadena PEM por nodo (primero la hoja, con usos de cliente y servidor). Anuncia un `host:port` local concreto cuyo DNS o IP coincida con el SAN. El registro comprueba el host, no el rol ni el puerto. Usa nombres DNS distintos en producción; evita direcciones comodín. Protege el servicio de descubrimiento y los diagnósticos HTTP por separado.

```go
nano.Listen("seed-1.internal:24560",
    nano.WithSeed(),
    nano.WithClusterMTLS("/run/nano/ca.pem", "/run/nano/node.pem", "/run/nano/node.key"),
)
```

Comprueba `clusterMTLS: true` en `/stats` y prueba una solicitud y un envío inverso. No se permite mezclar modos. Valida un clúster seguro aparte antes de drenar el anterior y cambiar el tráfico. Para revertir, vuelve al anterior. Para rotar certificados, distribuye ambas raíces, cambia las hojas y retira la raíz antigua. Reinicia los nodos en cada fase para renovar las conexiones.
