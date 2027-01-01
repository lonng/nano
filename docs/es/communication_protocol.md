---
title: Protocolo de comunicación
description: "Especificación completa del protocolo binario en dos capas de Nano: entramado de paquetes, negociación de handshake, dictVersion, heartbeats, Kick y codificación de mensajes."
group: protocol
order: 10
---

# Protocolo de comunicación

Nano implementa un protocolo binario compacto de dos capas compatible con los clientes existentes de la familia Pomelo:

1. **Capa de paquetes**: Delimita paquetes discretos sobre transportes orientados a flujo (TCP, TCP+TLS, WebSocket, WSS o `cluster.Transport` personalizado), gestionando la negociación de handshake, los heartbeats y las desconexiones iniciadas por el servidor.
2. **Capa de mensajes**: Codifica tipos de mensaje, IDs de correlación solicitud/respuesta, identificadores de ruta opcionalmente comprimidos por diccionario y cargas útiles de aplicación codificadas mediante códec (Protocol Buffers con `codec.Protobuf()` o JSON con `codec.JSON()`).

![Capas del protocolo de Nano](../images/data-trans.svg)

## Capa de paquetes

Los paquetes se dividen en dos categorías: **paquetes de control** (`Handshake`, `HandshakeAck`, `Heartbeat`, `Kick`) y **paquetes de datos** (`Data`), que transportan tramas codificadas de la capa de mensajes.

### Formato de paquete

Cada paquete comienza con una cabecera fija de 4 bytes seguida de un cuerpo de longitud variable:

![Formato de paquete](../images/packet-format.svg)

| Campo | Tamaño | Codificación y restricciones |
| --- | --- | --- |
| `type` | 1 byte | Tipo de paquete sin signo (`0x01`–`0x05`). Cualquier valor fuera de este rango hace que el decodificador devuelva `packet.ErrWrongPacketType` y cierre la conexión. |
| `length` | 3 bytes | Longitud de la carga útil en bytes como entero sin signo de 24 bits en big-endian (`0 <= length <= 65536`). Superar `framing.MaxPacketSize` (64 KiB, `internal/framing`) cierra la conexión con `framing.ErrPacketSizeExceeded`. |
| `body` | `length` bytes | Carga útil binaria (vacía cuando `length == 0`). |

Tipos de paquete:

| Código | Nombre | Cuerpo | Descripción |
| --- | --- | --- | --- |
| `0x01` | **Handshake** | JSON UTF-8 | Solicitud de handshake del cliente y respuesta de handshake del servidor (aceptación o rechazo). |
| `0x02` | **HandshakeAck** | Vacío (`len = 0`) | Acuse de recibo del cliente que pasa la sesión al estado operativo. |
| `0x03` | **Heartbeat** | Vacío (`len = 0`) | Sonda periódica de ping/pong para mantener viva la conexión. |
| `0x04` | **Data** | Mensaje codificado | Mensaje de aplicación delimitado por la capa de mensajes. |
| `0x05` | **Kick** | JSON UTF-8 opcional | Aviso de desconexión iniciado por el servidor antes de cerrar el socket. |

### Negociación de handshake

Inmediatamente después de establecer la conexión de transporte, el cliente y el servidor intercambian metadatos JSON dentro de paquetes `Handshake` (`0x01`). Si se configura `nano.WithHandshakeTimeout`, el servidor impone un límite de lectura hasta recibir `HandshakeAck`.

![Flujo de handshake](../images/handshake.svg)

#### Solicitud de handshake del cliente

```json
{
  "sys": {
    "version": "1.2.0",
    "type": "go-client",
    "dictVersion": "9a4f3c1e7b2048d1"
  },
  "user": {
    "token": "eyJhbGciOi..."
  }
}
```

- `sys.version`: Cadena de versión del SDK de cliente o de la aplicación.
- `sys.type`: Identificador de plataforma o SDK del cliente (por ejemplo, `js-websocket`, `ios`, `android`, `go-client`).
- `sys.dictVersion`: Resumen hexadecimal opcional de 16 caracteres almacenado en caché de un handshake anterior. Si coincide con la versión actual del diccionario del servidor, este omite `sys.dict` en la respuesta.
- `user`: Metadatos opcionales definidos por la aplicación e inspeccionados por `nano.WithHandshakeValidator` o `nano.WithHandshakeHandler`.

#### Respuesta de handshake del servidor (Éxito — `200`)

```json
{
  "code": 200,
  "sys": {
    "heartbeat": 30,
    "servertime": 1700000000,
    "dictVersion": "9a4f3c1e7b2048d1",
    "dict": {
      "room.join": 1,
      "room.message": 2,
      "onMessage": 3
    }
  },
  "user": {
    "region": "ap-east-1"
  }
}
```

- `code`: `200` (`cluster.HandshakeCodeOK`) en caso de éxito.
- `sys.heartbeat`: Intervalo de heartbeat negociado en segundos (`float64` derivado de `nano.WithHeartbeatInterval`).
- `sys.servertime`: Marca temporal Unix UTC actual del servidor en segundos.
- `sys.dictVersion`: Presente cuando `nano.WithDictionary` está configurado; corresponde a los primeros 16 caracteres hexadecimales del hash SHA-256 de los pares ordenados `route=code;`.
- `sys.dict`: Presente cuando hay un diccionario de rutas configurado **y** el cliente no ha enviado un `sys.dictVersion` coincidente.
- `user`: Presente cuando `nano.WithHandshakeHandler` devuelve un valor distinto de `nil`.

#### Respuesta de handshake del servidor (Rechazo — `500` / `501`)

Cuando `WithHandshakeValidator` o `WithHandshakeHandler` devuelve un error, Nano envía un paquete `Handshake` de rechazo antes de cerrar el socket:

```json
{
  "code": 501,
  "message": "client version too old"
}
```

- Devolver `*cluster.HandshakeError{Code: cluster.HandshakeCodeOldClient, Message: "..."}` envía el código `501` (`HandshakeCodeOldClient`) junto con el mensaje personalizado.
- Devolver cualquier otro error distinto de `nil` envía el código `500` (`cluster.HandshakeCodeError`).

#### Finalización del handshake

Tras recibir una respuesta `200`, el cliente envía un paquete `HandshakeAck` (`0x02`) vacío. Cualquier paquete `Data` (`0x04`) enviado antes de `HandshakeAck` es rechazado y provoca el cierre de la conexión.

### Heartbeat

Un paquete `Heartbeat` (`0x03`) tiene un cuerpo vacío (`length = 0`).

![Flujo de heartbeat](../images/heartbeat.svg)

- El servidor envía un paquete `Heartbeat` cada intervalo `Heartbeat` (`nano.WithHeartbeatInterval`, `30s` por defecto).
- Los clientes responden con `Heartbeat` (cualquier paquete entrante válido también actualiza la marca de tiempo `lastAt` de la sesión).
- Si no llega ningún paquete durante más de `2 * Heartbeat`, el servidor cierra la conexión y dispara `component.SessionCloser` (en el carril del planificador de cada componente) y `session.Lifetime.OnClosed`.

### Paquete Kick

Llamar a `s.Kick(reason)` (o activar `nano.WithSingleSession` al vincular un UID duplicado) escribe un paquete `Kick` (`0x05`) bajo mejor esfuerzo antes de cerrar la conexión.

- Cuando `reason` no está vacío, el cuerpo del paquete es JSON UTF-8:

```json
{"reason":"duplicate login"}
```

- Cuando `reason` está vacío, el cuerpo del paquete tiene `length = 0`.
- En modo clúster, invocar `s.Kick(reason)` desde un nodo Domain reenvía una llamada RPC `CloseSession` con `Kick: true` y `Reason` al nodo Edge de origen, el cual entrega la trama `Kick` al cliente.

## Capa de mensajes

Cada paquete `Data` (`0x04`) transporta un mensaje codificado con una cabecera de longitud variable seguida de la carga útil serializada de aplicación.

![Cabecera de mensaje](../images/message-header.svg)

Campos de la cabecera:

- **Flag** (1 byte, obligatorio): Codifica el tipo de mensaje y el bit de compresión de ruta.
- **Message ID** (0–10 bytes, opcional): Presente únicamente en `Request` y `Response`; entero sin signo de 64 bits codificado como varint base-128 en little-endian (7 bits de datos por byte, con MSB en `1` indicando continuación).
- **Route** (opcional): Presente en `Request`, `Notify` y `Push`; omitido en `Response`.

### Byte Flag

![Campo Flag](../images/message-flag.svg)

- **Bits 7–4** (4 bits): Reservados (`0000`).
- **Bits 3–1** (3 bits): Tipo de mensaje (`0x00`–`0x03`).
- **Bit 0** (1 bit): Indicador de compresión de ruta (`1` = código de diccionario de 2 bytes en big-endian, `0` = cadena de ruta UTF-8 precedida de longitud).

### Tipos de mensaje

![Tipos de mensaje](../images/message-type.svg)

| Tipo | Bits 3–1 | Campos de cabecera en red |
| --- | --- | --- |
| `Request` (`0x00`) | `000` | `<flag>` `<message id>` `<route>` |
| `Notify` (`0x01`) | `001` | `<flag>` `<route>` |
| `Response` (`0x02`) | `010` | `<flag>` `<message id>` |
| `Push` (`0x03`) | `011` | `<flag>` `<route>` |

### Codificación de ruta

![Compresión de rutas](../images/route-compre.svg)

- **Comprimida (`bit 0 == 1`)**: Entero sin signo de 2 bytes en big-endian (`uint16`) resuelto mediante el diccionario del handshake.
- **Sin comprimir (`bit 0 == 0`)**: Prefijo de longitud sin signo de 1 byte (`uint8`, máximo 255 bytes) seguido de los bytes UTF-8 de la ruta.
