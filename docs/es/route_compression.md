---
title: Compresión de rutas
description: "Reduce la sobrecarga de red mediante códigos de diccionario de rutas de 2 bytes y caché de reconexión dictVersion con SHA-256."
group: protocol
order: 20
---

# Compresión de rutas

## Motivación

Cada mensaje enrutable de Nano (`Request`, `Notify` y `Push`) incluye un nombre de ruta como `room.broadcast` o `onPlayerState`. En videojuegos multijugador en tiempo real y móviles donde las cargas útiles son pequeñas y frecuentes, repetir cadenas de ruta UTF-8 completas en cada paquete desperdicia un ancho de banda considerable.

La compresión de rutas te permite mantener nombres de ruta descriptivos en tu código Go mientras transmites solo **2 bytes** por cada ruta comprimida a través de la red.

![Compresión de rutas](../images/route-compre.svg)

## Cómo funciona

1. Al iniciar el servidor, registras un mapa estático `map[string]uint16` que asigna nombres de ruta a códigos numéricos mediante `nano.WithDictionary`.
2. Nano calcula de forma determinista un resumen hexadecimal SHA-256 de 16 caracteres (`dictVersion`) a partir de los pares ordenados `route=code;`.
3. En el primer handshake de un cliente, el servidor devuelve tanto `sys.dictVersion` como `sys.dict` dentro de la respuesta de handshake `200`.
4. Para cualquier ruta incluida en el diccionario, tanto el cliente como el servidor activan el bit 0 del byte flag del mensaje a `1` y codifican el código `uint16` de 2 bytes en big-endian en lugar de la cadena UTF-8 precedida de longitud.
5. Las rutas que no figuran en el diccionario siguen funcionando de manera transparente sin comprimir (`bit 0 == 0`).

## Caché de reconexión con `dictVersion`

Los clientes móviles y con conexiones inalámbricas inestables se reconectan con frecuencia. Para evitar reenviar un diccionario de rutas grande en cada reconexión:

1. El cliente almacena localmente `(dictVersion, dict)` después de su primer handshake.
2. En los handshakes posteriores, el cliente envía `sys.dictVersion` en su solicitud de handshake:

```json
{
  "sys": {
    "version": "1.2.0",
    "dictVersion": "9a4f3c1e7b2048d1"
  }
}
```

3. Cuando el `sys.dictVersion` del cliente coincide con el resumen actual del servidor, Nano sigue devolviendo `sys.dictVersion` como confirmación y **omite `sys.dict`** de la respuesta.
4. Cuando el servidor despliega un diccionario actualizado, su `dictVersion` cambia automáticamente y los clientes reciben el nuevo `sys.dict` en su siguiente handshake.

## Configuración del servidor

```go
dict := map[string]uint16{
	"edge.Login":     1,
	"room.Join":      2,
	"room.Broadcast": 3,
	"onMembers":      4,
	"onRoomMsg":      5,
}

nano.Listen(":3250",
	nano.WithDictionary(dict),
	nano.WithRegistry(registry),
)
```

## Buenas prácticas

- **Configura el diccionario una sola vez al arrancar**: `nano.WithDictionary` rellena la tabla de rutas a nivel de paquete de Nano antes de atender tráfico. Nunca modifiques el mapa después de llamar a `nano.Listen`.
- **Mantén códigos únicos y estables**: Cada cadena de ruta debe asociarse a un código `uint16` único (`1..65535`). Añade nuevas rutas con IDs libres en lugar de renumerar las existentes durante actualizaciones progresivas.
- **Combina con Protocol Buffers y coalescencia de escrituras**: Empareja `WithDictionary` con el códec predeterminado de Protocol Buffers de Nano (`codec.Protobuf()`) y `nano.WithWriteFlushInterval` para lograr el máximo rendimiento en sincronizaciones de estado de alta frecuencia.
