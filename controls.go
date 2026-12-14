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
	"context"
	"encoding/binary"
	"github.com/Gurux/gxcommon-go/v2"
)

// AvailableBaudRates returns the driver's standard rates in ascending order.
// A particular adapter may support only a subset.
func AvailableBaudRates() []int { return baudRates() }

// IsPortAvailable probes whether the named device can be opened and closed.
// Probing a real serial port may change its modem lines.
func IsPortAvailable(name string) bool { return name != "" && probePort(name) }

// SetDTR changes the DTR output or its initial value while closed.
func (g *GXSerial) SetDTR(on bool) error { return g.setLine(true, on) }

// SetRTS changes RTS unless the driver owns direction or flow control.
func (g *GXSerial) SetRTS(on bool) error { return g.setLine(false, on) }
func (g *GXSerial) setLine(dtr, on bool) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !dtr && (g.RS485 || g.Handshake&gxcommon.HandshakeRequestToSend != 0) {
		return gxcommon.ErrInvalidArgument
	}
	if g.s.isOpen() {
		if err := g.s.line(dtr, on); err != nil {
			return err
		}
	}
	if dtr {
		g.DTREnable = on
	} else {
		g.RTSEnable = on
	}
	return nil
}

// CTS reports the clear-to-send signal on an open native port.
func (g *GXSerial) CTS() (bool, error) { return g.signal(0) }

// DSR reports the data-set-ready signal on an open native port.
func (g *GXSerial) DSR() (bool, error) { return g.signal(1) }

// CarrierDetect reports the carrier-detect signal on an open native port.
func (g *GXSerial) CarrierDetect() (bool, error) { return g.signal(2) }
func (g *GXSerial) signal(index int) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.s.isOpen() {
		return false, gxcommon.ErrConnectionClosed
	}
	return g.s.signal(index)
}

// DiscardInputBuffer flushes the native input queue and resets buffered receives.
func (g *GXSerial) DiscardInputBuffer() error {
	if err := g.flush(true); err != nil {
		return err
	}
	g.ResetSynchronousBuffer()
	return nil
}

// DiscardOutputBuffer discards pending bytes in the driver's output queue.
func (g *GXSerial) DiscardOutputBuffer() error { return g.flush(false) }
func (g *GXSerial) flush(input bool) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.s.isOpen() {
		return gxcommon.ErrConnectionClosed
	}
	return g.s.flush(input)
}

// Receive waits for data subject to ReadTimeout and p.WaitTime.
func (g *GXSerial) Receive(p *gxcommon.ReceiveParameters) (bool, error) {
	return g.ReceiveContext(context.Background(), p)
}

// ReceiveContext returns context.DeadlineExceeded when ReadTimeout expires.
func (g *GXSerial) ReceiveContext(ctx context.Context, p *gxcommon.ReceiveParameters) (bool, error) {
	if g.ReadTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, g.ReadTimeout)
		defer cancel()
	}
	return g.MediaBase.ReceiveContext(ctx, p)
}

// Send encodes data in big-endian order and applies WriteTimeout.
func (g *GXSerial) Send(data any, receiver string) error {
	b, err := gxcommon.ToBytes(data, binary.BigEndian)
	if err != nil {
		return err
	}
	return g.SendContext(context.Background(), b, receiver)
}

// SendContext uses the earlier of the caller's deadline and WriteTimeout.
func (g *GXSerial) SendContext(ctx context.Context, b []byte, receiver string) error {
	if g.WriteTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, g.WriteTimeout)
		defer cancel()
	}
	return g.MediaBase.SendContext(ctx, b, receiver)
}
