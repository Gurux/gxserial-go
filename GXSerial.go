// --------------------------------------------------------------------------
// Gurux Ltd
//
// Copyright (c) Gurux Ltd.
//
// This file is part of Gurux Device Framework.
//
// Commit: $Format:%H$
// Date:   $Format:%cI$
//
// This software is available under either of the following licenses:
//
// 1. GNU General Public License, version 2 only (GPL-2.0-only).
//    See the LICENSE file included with this distribution.
//
// 2. A commercial license granted by Gurux Ltd under a separate written
//    agreement. Use under this option requires a valid commercial license
//    and is governed by the terms of that agreement.
//
// If you have not obtained a commercial license from Gurux Ltd,
// use of this software is governed by GPL-2.0-only.
//
// Commercial licensing: https://www.gurux.fi/
//
// SPDX-License-Identifier: GPL-2.0-only OR LicenseRef-Gurux-Commercial
// --------------------------------------------------------------------------

package gxserial

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"

	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Gurux/gxcommon-go/v2"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// GXSerial implements serial-port-based media that satisfies gxcommon.Media.
// It stores serial configuration, I/O counters, event callbacks, and trace settings.
type GXSerial struct {
	// StreamFactory optionally supplies an owned connection instead of a native port.
	StreamFactory func(context.Context) (gxcommon.Transport, error)
	// Port identifies the serial device.
	Port string
	// RS485 requests automatic RTS direction control from the native driver.
	RS485 bool
	// ReadTimeout bounds synchronous receives. Zero uses the caller's deadline.
	ReadTimeout time.Duration
	// WriteTimeout bounds writes, including time queued for a prior send.
	WriteTimeout time.Duration
	// Handshake selects software or hardware flow control.
	Handshake gxcommon.Handshake
	// DTREnable asserts the data terminal ready line when opening.
	DTREnable bool
	// RTSEnable asserts request to send when hardware flow control is off.
	RTSEnable bool
	baudRate  gxcommon.BaudRate
	dataBits  int
	stopBits  gxcommon.StopBits
	parity    gxcommon.Parity

	gxcommon.MediaBase
	mu sync.Mutex
	s  port
}

// NewGXSerial creates a GXSerial with the given serial settings.
// Configure the port before opening it. DTR and RTS default to enabled.
//
// Example:
//
//	media := NewGXSerial("COM1", gxcommon.BaudRate(9600), 8, gxcommon.ParityNone, gxcommon.StopBitsOne)
//	if err := media.Open(); err != nil {
//		// handle open error
//	}
//	defer media.Close()
func NewGXSerial(port string,
	baudRate gxcommon.BaudRate,
	dataBits int,
	parity gxcommon.Parity,
	stopBits gxcommon.StopBits) *GXSerial {
	g := &GXSerial{DTREnable: true, RTSEnable: true, Port: port, baudRate: baudRate, dataBits: dataBits, stopBits: stopBits, parity: parity}
	return g
}

// PortNames returns the list of available serial ports for the
// current operating system.  The returned slice may be empty if no ports are found or an error occurs.
// Port names are platform‑specific (e.g., "COM1" on Windows, "/dev/ttyUSB0" on Linux).
func PortNames() ([]string, error) {
	return getPortNames()
}

// BaudRate returns the configured baud rate.
func (g *GXSerial) BaudRate() gxcommon.BaudRate {
	return g.baudRate
}

// SetBaudRate updates the configured baud rate.
// If the serial port is already open, the new value is applied immediately.
func (g *GXSerial) SetBaudRate(value gxcommon.BaudRate) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.baudRate = value
	if g.s.isOpen() {
		return g.s.setBaudRate(value)
	}
	return nil
}

// DataBits returns the configured number of data bits.
func (g *GXSerial) DataBits() int {
	return g.dataBits
}

// SetDataBits updates the configured number of data bits.
// If the serial port is already open, the new value is applied immediately.
func (g *GXSerial) SetDataBits(value int) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.dataBits = value
	if g.s.isOpen() {
		return g.s.setDataBits(value)
	}
	return nil
}

// StopBits returns the configured stop bits.
func (g *GXSerial) StopBits() gxcommon.StopBits {
	return g.stopBits
}

// SetStopBits updates the configured stop bits.
// If the serial port is already open, the new value is applied immediately.
func (g *GXSerial) SetStopBits(value gxcommon.StopBits) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.stopBits = value
	if g.s.isOpen() {
		return g.s.setStopBits(value)
	}
	return nil
}

// Parity returns the configured parity mode.
func (g *GXSerial) Parity() gxcommon.Parity {
	return g.parity
}

// SetParity updates the configured parity mode.
// If the serial port is already open, the new value is applied immediately.
func (g *GXSerial) SetParity(value gxcommon.Parity) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.parity = value
	if g.s.isOpen() {
		return g.s.setParity(value)
	}
	return nil
}

// BytesToRead returns bytes currently available in the read buffer.
// If the port is closed, zero is returned.
func (g *GXSerial) BytesToRead() (int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.s.isOpen() {
		return g.s.getBytesToRead()
	}
	return 0, nil
}

// BytesToWrite returns bytes currently queued in the write buffer.
// If the port is closed, zero is returned.
func (g *GXSerial) BytesToWrite() (int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.s.isOpen() {
		return g.s.getBytesToWrite()
	}
	return 0, nil
}

// String returns the serial settings as a human-readable string.
func (g *GXSerial) String() string {
	return fmt.Sprintf("%s %s %d %s %s", g.Port, g.baudRate, g.dataBits, g.stopBits, g.parity)
}

// Name returns the media name, which is the configured serial port.
func (g *GXSerial) Name() string {
	return fmt.Sprint(g.Port)
}

// Copy copies serial configuration and trace settings into target.
// Target must be *GXSerial.
func (g *GXSerial) Copy(target gxcommon.Media) error {
	switch dst := target.(type) {
	case *GXSerial:
		dst.Port = g.Port
		dst.RS485, dst.ReadTimeout, dst.WriteTimeout = g.RS485, g.ReadTimeout, g.WriteTimeout
		dst.baudRate = g.baudRate
		dst.dataBits = g.dataBits
		dst.stopBits = g.stopBits
		dst.parity = g.parity
		dst.Handshake = g.Handshake
		dst.DTREnable = g.DTREnable
		dst.RTSEnable = g.RTSEnable
		_ = dst.SetTrace(g.Trace())
		dst.SetEOP(g.EOP())
		dst.SetConfigurableSettings(g.ConfigurableSettings())
	default:
		return fmt.Errorf("copy: target is %T; want *GXSerial", target)
	}
	return nil
}

// MediaType returns the media type name.
func (g *GXSerial) MediaType() string {
	return "Serial"
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	if err := xml.EscapeText(&buf, []byte(s)); err != nil {
		return s
	}
	return buf.String()
}

// Settings serializes current serial settings into an XML fragment.
func (g *GXSerial) Settings() string {
	var b strings.Builder
	if g.Port != "" {
		fmt.Fprintf(&b, "<Port>%s</Port>\n", xmlEscape(g.Port))
	}
	if g.baudRate != 0 {
		fmt.Fprintf(&b, "<Bps>%d</Bps>\n", g.baudRate)
	}
	if g.dataBits != 0 {
		fmt.Fprintf(&b, "<ByteSize>%d</ByteSize>\n", g.dataBits)
	}
	if g.stopBits != 0 {
		fmt.Fprintf(&b, "<StopBits>%d</StopBits>\n", g.stopBits)
	}
	fmt.Fprintf(&b, "<Parity>%d</Parity>\n<Handshake>%d</Handshake>\n<DtrEnable>%t</DtrEnable>\n<RtsEnable>%t</RtsEnable>\n", g.parity, g.Handshake, g.DTREnable, g.RTSEnable)
	fmt.Fprintf(&b, "<RS485>%t</RS485>\n<ReadTimeout>%d</ReadTimeout>\n<WriteTimeout>%d</WriteTimeout>\n", g.RS485, g.ReadTimeout.Milliseconds(), g.WriteTimeout.Milliseconds())
	return b.String()
}

// SetSettings loads serial settings from an XML fragment.
// Unknown tags are ignored.
func (g *GXSerial) SetSettings(value string) error {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	type xmlSettings struct {
		Serial                      *xmlSettings
		RS485                       *bool
		ReadTimeout, WriteTimeout   *int64
		Port, PortName              *string
		Bps, BaudRate               *gxcommon.BaudRate
		ByteSize, DataBits          *int
		Parity, StopBits, Handshake *string
		DtrEnable, RtsEnable        *bool
	}
	var x xmlSettings
	x, err := gxcommon.DecodeSettings(value, x, false)
	if err != nil {
		return err
	}
	if x.Serial != nil {
		x = *x.Serial
	}
	v := g.settings()
	if x.RS485 != nil {
		v.RS485 = *x.RS485
	}
	if x.ReadTimeout != nil {
		v.ReadTimeout = *x.ReadTimeout
	}
	if x.WriteTimeout != nil {
		v.WriteTimeout = *x.WriteTimeout
	}
	if x.Port == nil {
		x.Port = x.PortName
	}
	if x.Port != nil {
		v.PortName = *x.Port
	}
	if x.Bps == nil {
		x.Bps = x.BaudRate
	}
	if x.Bps != nil {
		v.BaudRate = *x.Bps
	}
	if x.ByteSize == nil {
		x.ByteSize = x.DataBits
	}
	if x.ByteSize != nil {
		v.DataBits = *x.ByteSize
	}
	if x.DtrEnable != nil {
		v.DtrEnable = *x.DtrEnable
	}
	if x.RtsEnable != nil {
		v.RtsEnable = *x.RtsEnable
	}
	if err := parseEnum(x.Parity, &v.Parity, gxcommon.ParseParity); err != nil {
		return err
	}
	if err := parseEnum(x.StopBits, &v.StopBits, gxcommon.ParseStopBits); err != nil {
		return err
	}
	if err := parseEnum(x.Handshake, &v.Handshake, gxcommon.ParseHandshake); err != nil {
		return err
	}
	return g.apply(v)
}

func parseEnum[T ~int](s *string, dst *T, parse func(string) (T, error)) error {
	if s == nil {
		return nil
	}
	value := strings.TrimSpace(*s)
	if n, err := strconv.Atoi(value); err == nil {
		*dst = T(n)
		return nil
	}
	v, err := parse(value)
	if err == nil {
		*dst = v
	}
	return err
}

type portSettings struct {
	PortName                  string
	BaudRate                  gxcommon.BaudRate
	DataBits                  int
	Parity                    gxcommon.Parity
	StopBits                  gxcommon.StopBits
	Handshake                 gxcommon.Handshake
	DtrEnable, RtsEnable      bool
	RS485                     bool
	ReadTimeout, WriteTimeout int64
}

func (g *GXSerial) settings() portSettings {
	return portSettings{g.Port, g.baudRate, g.dataBits, g.parity, g.stopBits, g.Handshake, g.DTREnable, g.RTSEnable, g.RS485, g.ReadTimeout.Milliseconds(), g.WriteTimeout.Milliseconds()}
}

func (g *GXSerial) apply(v portSettings) error {
	if v.ReadTimeout < 0 || v.WriteTimeout < 0 || v.ReadTimeout > 1<<31-1 || v.WriteTimeout > 1<<31-1 {
		return gxcommon.ErrArgumentOutOfRange
	}
	err := g.ConfigureClosed(func() {
		g.RS485 = v.RS485
		g.ReadTimeout = time.Duration(v.ReadTimeout) * time.Millisecond
		g.WriteTimeout = time.Duration(v.WriteTimeout) * time.Millisecond
		g.Port, g.baudRate, g.dataBits, g.parity, g.stopBits = v.PortName, v.BaudRate, v.DataBits, v.Parity, v.StopBits
		g.Handshake, g.DTREnable, g.RTSEnable = v.Handshake, v.DtrEnable, v.RtsEnable
	})
	if err == nil {
		g.PropertyChanged(g, "Settings")
	}
	return err
}

// JSONSettings serializes native serial settings using the C# property names.
func (g *GXSerial) JSONSettings() (string, error) {
	b, err := json.Marshal(g.settings())
	return string(b), err
}

// SetJSONSettings replaces settings while closed. Omitted fields use serial defaults.
func (g *GXSerial) SetJSONSettings(value string) error {
	v := portSettings{BaudRate: 9600, DataBits: 8, StopBits: gxcommon.StopBitsOne, DtrEnable: true, RtsEnable: true}
	v, err := gxcommon.DecodeSettings(value, v, true)
	if err != nil {
		return err
	}
	return g.apply(v)
}

// ValidationErrors reports every invalid native serial setting.
func (g *GXSerial) ValidationErrors() []error {
	var errs []error
	check := func(b bool, key string) {
		if b {
			errs = append(errs, gxcommon.ValidationError{PropertyName: key, Code: "InvalidValue", Cause: gxcommon.ErrInvalidArgument})
		}
	}
	if strings.TrimSpace(g.Port) == "" && g.StreamFactory == nil {
		errs = append(errs, gxcommon.ValidationError{PropertyName: "Port", Code: "Required", Cause: errors.New(message.NewPrinter(gxcommon.Language()).Sprintf("msg.no_serial_port_selected"))})
	}
	check(g.baudRate <= 0, "BaudRate")
	check(g.dataBits < 5 || g.dataBits > 8, "DataBits")
	check(g.stopBits < gxcommon.StopBitsOne || g.stopBits > gxcommon.StopBitsOnePointFive, "StopBits")
	check(g.parity < 0 || g.parity > gxcommon.ParitySpace, "Parity")
	check(g.Handshake < 0 || g.Handshake > gxcommon.HandshakeRequestToSendXONXOFF, "Handshake")
	check(g.RS485 && g.Handshake&gxcommon.HandshakeRequestToSend != 0, "RS485")
	check(g.ReadTimeout < 0, "ReadTimeout")
	check(g.WriteTimeout < 0, "WriteTimeout")
	return errs
}

// Validate joins the errors in ValidationErrors.
func (g *GXSerial) Validate() error { return errors.Join(g.ValidationErrors()...) }

var _ gxcommon.ContextMedia = (*GXSerial)(nil)

// Open establishes a connection until Close is called.
func (g *GXSerial) Open() error { return g.OpenContext(context.Background()) }

// OpenContext acquires a fresh session. Native port setup checks cancellation before and after the OS call.
func (g *GXSerial) OpenContext(ctx context.Context) error {
	return g.OpenTransport(ctx, g, func(ctx context.Context) (gxcommon.Transport, error) {
		if err := g.Validate(); err != nil {
			return nil, err
		}
		if g.StreamFactory != nil {
			return g.StreamFactory(ctx)
		}
		g.mu.Lock()
		defer g.mu.Unlock()
		if err := openPort(g); err != nil {
			return nil, err
		}
		if g.RS485 {
			if err := g.s.enableRS485(); err != nil {
				_ = g.s.close()
				return nil, err
			}
		}
		return &serialStream{media: g}, nil
	})
}

type serialStream struct {
	media  *GXSerial
	io     sync.RWMutex
	closed bool
}

func (s *serialStream) ReadPacket() ([]byte, error) {
	s.io.RLock()
	defer s.io.RUnlock()
	if s.closed {
		return nil, gxcommon.ErrConnectionClosed
	}
	return s.media.s.read()
}

func (s *serialStream) WriteContext(ctx context.Context, b []byte, _ string) (int, error) {
	s.io.RLock()
	defer s.io.RUnlock()
	if s.closed {
		return 0, gxcommon.ErrConnectionClosed
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return s.media.s.writeContext(ctx, b)
}

func (s *serialStream) Close() error {
	g := s.media
	g.mu.Lock()
	defer g.mu.Unlock()
	g.s.interrupt()
	s.io.Lock()
	defer s.io.Unlock()
	s.closed = true
	return g.s.close()
}

func init() {
	if err := message.SetString(language.English, "msg.no_serial_port_selected", "Select a serial port."); err != nil {
		panic(err)
	}
	if err := message.SetString(language.Finnish, "msg.no_serial_port_selected", "Valitse sarjaportti."); err != nil {
		panic(err)
	}
}

// GetName calls [GXSerial.Name].
//
// Deprecated: Use [GXSerial.Name] instead.
func (g *GXSerial) GetName() string { return g.Name() }

// GetSettings calls [GXSerial.Settings].
//
// Deprecated: Use [GXSerial.Settings] instead.
func (g *GXSerial) GetSettings() string { return g.Settings() }

// GetMediaType calls [GXSerial.MediaType].
//
// Deprecated: Use [GXSerial.MediaType] instead.
func (g *GXSerial) GetMediaType() string { return g.MediaType() }

// GetPortNames calls [PortNames].
//
// Deprecated: Use [PortNames] instead.
func GetPortNames() ([]string, error) { return PortNames() }

// GetBytesToRead calls [GXSerial.BytesToRead].
//
// Deprecated: Use [GXSerial.BytesToRead] instead.
func (g *GXSerial) GetBytesToRead() (int, error) { return g.BytesToRead() }

// GetBytesToWrite calls [GXSerial.BytesToWrite].
//
// Deprecated: Use [GXSerial.BytesToWrite] instead.
func (g *GXSerial) GetBytesToWrite() (int, error) { return g.BytesToWrite() }
