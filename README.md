See An [Gurux](http://www.gurux.org/ "Gurux") for an overview.

Join the Gurux Community or follow [@Gurux](https://twitter.com/guruxorg "@Gurux") for project updates.

With the gurux.serial component you can send data synchronously or
asynchronously over a serial port.

The open source `gxserial` media component (by Gurux Ltd) is part of the
GXMedias family.  It exposes a simple programmatic interface that works the
same across supported platforms:

* Windows
* Linux
* macOS

For complete API documentation refer to the GoDoc site
(https://pkg.go.dev/github.com/Gurux/gxserial-go/v2) or browse the example in the
`example/` subdirectory.

Questions can be posted on the Gurux forum:
http://www.gurux.org/forum

Installation
============

```sh
go get github.com/Gurux/gxserial-go/v2
```

Quick start
===========

At a minimum you need to configure the port name and basic serial settings:

```go
media := gxserial.NewGXSerial("COM1", 9600, 8,
    gxcommon.ParityNone, gxcommon.StopBitsOne)
```

Optional callbacks let you observe errors, received data, state changes and
trace messages:

```go
media.SetOnError(func(m gxcommon.Media, err error) {
    log.Println("serial error:", err)
})
media.SetOnReceived(func(m gxcommon.Media, e gxcommon.ReceiveEventArgs) {
    fmt.Printf("async data: %s\n", e.String())
})
```

Open the connection before sending or receiving:

```go
if err := media.Open(); err != nil {
    log.Fatal(err)
}
defer media.Close()
```

Sending is straightforward:

```go
_ = media.Send([]byte("Hello world"), "")
```

Receiving is normally asynchronous (via the callback above), but you can
enter synchronous mode with `scope := media.BeginSynchronous()` and `defer scope.Close()` when implementing
request/response protocols.  See the example program for details.

Helper functions
----------------

- `gxserial.PortNames()` returns a slice of available port names on the
  current OS (`COM1`, `/dev/ttyUSB0`, etc.).

The API is documented on GoDoc; examples in this README are intentionally
minimal.

## Version 2

Import `github.com/Gurux/gxserial-go/v2` and `github.com/Gurux/gxcommon-go/v2` together.
Configure ReadTimeout and WriteTimeout as Go durations before opening the port. XML and JSON use milliseconds. ReadTimeout applies to synchronous receives. A context timeout can leave a partial transmission.

Use AvailableBaudRates for standard rates and IsPortAvailable for an actual open probe. Probing can change modem signals. SetDTR and SetRTS control outputs. CTS, DSR and CarrierDetect read modem inputs. DiscardInputBuffer resets pending receives. DiscardOutputBuffer flushes unsent driver bytes.

For RS-485 set RS485 before opening. Linux uses the kernel serial RS-485 ioctl, Windows requests RTS toggle mode, and macOS returns an unsupported-operation error. An adapter with automatic direction control can operate as a regular serial port.

Bluetooth Classic uses a paired virtual serial port or, on Linux, `media.StreamFactory = gxserial.RFCOMM(address, channel)`. For BLE build with `go test -tags ble ./...`, enable the TinyGo Bluetooth adapter, and set `media.StreamFactory = profile.Connect`. A BLEProfile specifies the adapter, device address and service, notify and write UUIDs. The write characteristic must support writes without response. Native discovery can block until the OS completes its request.

