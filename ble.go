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

//go:build ble

package gxserial

import (
	"context"
	"io"
	"sync"

	"github.com/Gurux/gxcommon-go/v2"
	"tinygo.org/x/bluetooth"
)

// BLEProfile identifies the GATT service and notification/write characteristics.
// Build with -tags ble. The caller enables and owns the adapter.
type BLEProfile struct {
	Adapter              *bluetooth.Adapter
	Address              bluetooth.Address
	Service, Read, Write bluetooth.UUID
}

// Connect is a GXSerial StreamFactory. Native discovery is synchronous.
// Cancellation is checked between native calls. Close disconnects the device.
func (p BLEProfile) Connect(ctx context.Context) (gxcommon.Transport, error) {
	if p.Adapter == nil {
		return nil, gxcommon.ErrInvalidArgument
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	d, err := p.Adapter.Connect(p.Address, bluetooth.ConnectionParams{})
	if err != nil {
		return nil, err
	}
	s := &bleStream{device: d, data: make(chan []byte, 64), done: make(chan struct{}), overflow: make(chan struct{}, 1), chunk: 20}
	if err := s.discover(ctx, p); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

type bleStream struct {
	device   bluetooth.Device
	write    bluetooth.DeviceCharacteristic
	data     chan []byte
	done     chan struct{}
	overflow chan struct{}
	once     sync.Once
	chunk    int
}

func (s *bleStream) discover(ctx context.Context, p BLEProfile) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	services, err := s.device.DiscoverServices([]bluetooth.UUID{p.Service})
	if err != nil {
		return err
	}
	if len(services) == 0 {
		return gxcommon.ErrInvalidArgument
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	chars, err := services[0].DiscoverCharacteristics(nil)
	if err != nil {
		return err
	}
	var read *bluetooth.DeviceCharacteristic
	var found bool
	for i := range chars {
		if chars[i].UUID() == p.Read {
			read = &chars[i]
		}
		if chars[i].UUID() == p.Write {
			s.write = chars[i]
			found = true
		}
	}
	if read == nil || !found {
		return gxcommon.ErrInvalidArgument
	}
	if mtu, err := s.write.GetMTU(); err == nil && mtu > 3 {
		s.chunk = int(mtu) - 3
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return read.EnableNotifications(func(b []byte) {
		select {
		case <-s.done:
			return
		case s.data <- append([]byte(nil), b...):
		default:
			select {
			case s.overflow <- struct{}{}:
			default:
			}
		}
	})
}

func (s *bleStream) ReadPacket() ([]byte, error) {
	select {
	case <-s.done:
		return nil, gxcommon.ErrConnectionClosed
	case <-s.overflow:
		return nil, gxcommon.ErrReceiveCapacityExceeded
	case b := <-s.data:
		return b, nil
	}
}
func (s *bleStream) WriteContext(ctx context.Context, b []byte, _ string) (int, error) {
	n := 0
	for n < len(b) {
		select {
		case <-ctx.Done():
			return n, ctx.Err()
		case <-s.done:
			return n, gxcommon.ErrConnectionClosed
		default:
		}
		k, err := s.write.WriteWithoutResponse(b[n:min(n+s.chunk, len(b))])
		if err != nil {
			return n, err
		}
		if k == 0 {
			return n, io.ErrShortWrite
		}
		n += k
	}
	return n, nil
}

func (s *bleStream) Close() error {
	var err error
	s.once.Do(func() { close(s.done); err = s.device.Disconnect() })
	return err
}
