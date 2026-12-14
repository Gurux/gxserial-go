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

//go:build linux || darwin

package gxserial

import (
	"context"
	"os"
	"sort"

	"github.com/Gurux/gxcommon-go/v2"
	"golang.org/x/sys/unix"
)

func (p *port) interrupt() { _, _ = p.w.Write([]byte{1}) }

// Poll the nonblocking descriptor together with the shutdown pipe. A short
// timeout bounds cancellation latency without a goroutine per write.
func (p *port) writeContext(ctx context.Context, b []byte) (int, error) {
	fds := []unix.PollFd{{Fd: int32(p.fd), Events: unix.POLLOUT}, {Fd: int32(p.r.Fd()), Events: unix.POLLIN}}
	n := 0
	for n < len(b) {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		ready, err := unix.Poll(fds, 25)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return n, err
		}
		if ready == 0 {
			continue
		}
		if fds[1].Revents != 0 {
			return n, gxcommon.ErrConnectionClosed
		}
		k, err := unix.Write(p.fd, b[n:])
		if err == unix.EAGAIN || err == unix.EINTR {
			continue
		}
		if err != nil {
			return n, err
		}
		n += k
	}
	return n, nil
}

func (g *GXSerial) configureLines(fd int) error {
	bits, err := unix.IoctlGetInt(fd, unix.TIOCMGET)
	if err == unix.ENOTTY {
		return nil
	}
	if err != nil {
		return err
	}
	bits &^= unix.TIOCM_DTR
	if g.DTREnable {
		bits |= unix.TIOCM_DTR
	}
	if g.Handshake&gxcommon.HandshakeRequestToSend == 0 {
		bits &^= unix.TIOCM_RTS
		if g.RTSEnable {
			bits |= unix.TIOCM_RTS
		}
	}
	return unix.IoctlSetPointerInt(fd, unix.TIOCMSET, bits)
}

func (p *port) read() ([]byte, error) {
	fds := []unix.PollFd{{Fd: int32(p.fd), Events: unix.POLLIN}, {Fd: int32(p.r.Fd()), Events: unix.POLLIN}}
	for {
		_, err := unix.Poll(fds, -1)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return nil, err
		}
		if fds[1].Revents != 0 {
			return nil, gxcommon.ErrConnectionClosed
		}
		buf := make([]byte, 4096)
		n, err := unix.Read(p.fd, buf)
		if err == unix.EINTR || err == unix.EAGAIN {
			continue
		}
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, gxcommon.ErrConnectionClosed
		}
		return buf[:n], nil
	}
}

func baudRates() []int {
	var rates []int
	for n := range toUnitBaudrate {
		if n > 0 {
			rates = append(rates, n)
		}
	}
	sort.Ints(rates)
	return rates
}
func probePort(name string) bool {
	fd, err := unix.Open(name, unix.O_RDWR|unix.O_NONBLOCK|unix.O_NOCTTY, 0)
	if err != nil {
		return false
	}
	f := os.NewFile(uintptr(fd), name)
	_, err = (&port{fd: fd, f: f}).getTermios()
	closeErr := f.Close()
	return err == nil && closeErr == nil
}
func (p *port) line(dtr, on bool) error {
	bit := unix.TIOCM_RTS
	if dtr {
		bit = unix.TIOCM_DTR
	}
	if on {
		return unix.IoctlSetPointerInt(p.fd, unix.TIOCMBIS, bit)
	}
	return unix.IoctlSetPointerInt(p.fd, unix.TIOCMBIC, bit)
}
func (p *port) signal(index int) (bool, error) {
	bits, err := unix.IoctlGetInt(p.fd, unix.TIOCMGET)
	return bits&[]int{unix.TIOCM_CTS, unix.TIOCM_DSR, unix.TIOCM_CAR}[index] != 0, err
}
