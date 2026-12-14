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
	"github.com/Gurux/gxcommon-go/v2"
	"golang.org/x/sys/unix"
	"net"
	"os"
)

// RFCOMM returns a StreamFactory for a Bluetooth Classic serial channel on
// Linux. Windows and macOS can use their paired virtual serial port directly.
func RFCOMM(address string, channel uint8) func(context.Context) (gxcommon.Transport, error) {
	return func(ctx context.Context) (gxcommon.Transport, error) {
		mac, err := net.ParseMAC(address)
		if err != nil || len(mac) != 6 || channel < 1 || channel > 30 {
			return nil, gxcommon.ErrInvalidArgument
		}
		addr := &unix.SockaddrRFCOMM{Channel: channel}
		for i, b := range mac {
			addr.Addr[5-i] = b
		}
		fd, err := unix.Socket(unix.AF_BLUETOOTH, unix.SOCK_STREAM|unix.SOCK_NONBLOCK|unix.SOCK_CLOEXEC, unix.BTPROTO_RFCOMM)
		if err != nil {
			return nil, err
		}
		f := os.NewFile(uintptr(fd), address)
		if err = unix.Connect(fd, addr); err == unix.EINPROGRESS {
			for {
				if err = ctx.Err(); err != nil {
					break
				}
				var n int
				n, err = unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLOUT}}, 25)
				if err == unix.EINTR {
					continue
				}
				if err != nil {
					break
				}
				if n > 0 {
					var code int
					code, err = unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_ERROR)
					if err == nil && code != 0 {
						err = unix.Errno(code)
					}
					break
				}
			}
		}
		if err != nil {
			_ = f.Close()
			return nil, err
		}
		r, w, err := os.Pipe()
		if err != nil {
			_ = f.Close()
			return nil, err
		}
		return &serialStream{media: &GXSerial{s: port{fd: fd, f: f, r: r, w: w}}}, nil
	}
}
