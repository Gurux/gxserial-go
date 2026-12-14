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

//go:build windows

package gxserial

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"github.com/Gurux/gxcommon-go/v2"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type port struct {
	h       windows.Handle
	ovRead  windows.Overlapped
	ovWrite windows.Overlapped
	closing windows.Handle
}

func (p *port) isOpen() bool {
	return p != nil && p.h != 0 && p.h != windows.InvalidHandle
}

// getPortNames retrieves the list of available serial port names on a Windows system by querying the registry.
func getPortNames() ([]string, error) {
	const path = `HARDWARE\DEVICEMAP\SERIALCOMM`

	key, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err != nil {
		if err == registry.ErrNotExist {
			return []string{}, nil
		}
		return nil, err
	}
	defer func() {
		_ = key.Close()
	}()

	valueNames, err := key.ReadValueNames(-1)
	if err != nil {
		return nil, err
	}

	var ports []string
	for _, name := range valueNames {
		port, _, err := key.GetStringValue(name)
		if err == nil {
			ports = append(ports, port)
		}
	}
	return ports, nil
}

const (
	dcbFBinary         = 1 << 0
	dcbFParity         = 1 << 1
	dcbFErrorChar      = 1 << 10
	dcbFNull           = 1 << 11
	dcbFAbortOnError   = 1 << 14
	dcbFDtrControlMask = 0x3 << 4  // bits 4-5
	dcbFRtsControlMask = 0x3 << 12 // bits 12-13
)

// XON/XOFF control characters
const (
	xon  byte = 0x11
	xoff byte = 0x13
)

// RTS/DTR control values (DCB 2-bit fields)
const (
	rtsControlDisable uint32 = 0
	dtrControlDisable uint32 = 0
)

func setBinary(d *windows.DCB, on bool) {
	if on {
		d.Flags |= dcbFBinary
	} else {
		d.Flags &^= dcbFBinary
	}
}
func setParityCheck(d *windows.DCB, on bool) {
	if on {
		d.Flags |= dcbFParity
	} else {
		d.Flags &^= dcbFParity
	}
}
func setNull(d *windows.DCB, on bool) {
	if on {
		d.Flags |= dcbFNull
	} else {
		d.Flags &^= dcbFNull
	}
}
func setErrorChar(d *windows.DCB, on bool) {
	if on {
		d.Flags |= dcbFErrorChar
	} else {
		d.Flags &^= dcbFErrorChar
	}
}
func setAbortOnError(d *windows.DCB, on bool) {
	if on {
		d.Flags |= dcbFAbortOnError
	} else {
		d.Flags &^= dcbFAbortOnError
	}
}
func setRtsControl(d *windows.DCB, val uint32) {
	d.Flags &^= dcbFRtsControlMask
	d.Flags |= (val & 0x3) << 12
}
func setDtrControl(d *windows.DCB, val uint32) {
	d.Flags &^= dcbFDtrControlMask
	d.Flags |= (val & 0x3) << 4
}

func (p *port) getCommState() (*windows.DCB, error) {
	if !p.isOpen() {
		return nil, errors.New("serial port is not open")
	}
	var d windows.DCB
	d.DCBlength = uint32(unsafe.Sizeof(d))
	if err := windows.GetCommState(p.h, &d); err != nil {
		return nil, fmt.Errorf("GetCommState failed: %w", err)
	}
	return &d, nil
}

func (p *port) setCommState(d *windows.DCB) error {
	if !p.isOpen() {
		return errors.New("serial port is not open")
	}
	if err := windows.SetCommState(p.h, d); err != nil {
		return fmt.Errorf("SetCommState failed: %w", err)
	}
	return nil
}

func (p *port) updateSettings(cfg *GXSerial) error {
	d, err := p.getCommState()
	if err != nil {
		return err
	}

	d.BaudRate = uint32(cfg.baudRate)
	d.ByteSize = byte(cfg.dataBits)
	d.Parity = byte(cfg.parity)

	switch cfg.stopBits {
	case gxcommon.StopBitsOne:
		d.StopBits = 0 // ONESTOPBIT
	case gxcommon.StopBitsOnePointFive:
		d.StopBits = 1
	case gxcommon.StopBitsTwo:
		d.StopBits = 2 // TWOSTOPBITS
	default:
		return gxcommon.ErrInvalidArgument
	}
	setParityCheck(d, d.Parity != 0)
	setBinary(d, true)
	setNull(d, false)
	setErrorChar(d, false)
	setAbortOnError(d, false)
	d.XonChar = xon
	d.XoffChar = xoff
	setRtsControl(d, rtsControlDisable)
	setDtrControl(d, dtrControlDisable)
	if cfg.DTREnable {
		setDtrControl(d, 1)
	}
	const ctsFlow = 1 << 2
	const softwareFlow = 1<<8 | 1<<9
	d.Flags &^= ctsFlow | softwareFlow
	if cfg.Handshake&gxcommon.HandshakeXONXOFF != 0 {
		d.Flags |= softwareFlow
	}
	if cfg.Handshake&gxcommon.HandshakeRequestToSend != 0 {
		d.Flags |= ctsFlow
		setRtsControl(d, 2)
	} else if cfg.RTSEnable {
		setRtsControl(d, 1)
	}
	return p.setCommState(d)
}

func (p *port) setBaudRate(value gxcommon.BaudRate) error {
	d, err := p.getCommState()
	if err != nil {
		return err
	}
	d.BaudRate = uint32(value)
	return p.setCommState(d)
}

func (p *port) setDataBits(value int) error {
	d, err := p.getCommState()
	if err != nil {
		return err
	}
	d.ByteSize = byte(value)
	return p.setCommState(d)
}

func (p *port) setStopBits(value gxcommon.StopBits) error {
	d, err := p.getCommState()
	if err != nil {
		return err
	}
	switch value {
	case gxcommon.StopBitsOne:
		d.StopBits = 0
	case gxcommon.StopBitsOnePointFive:
		d.StopBits = 1
	case gxcommon.StopBitsTwo:
		d.StopBits = 2
	default:
		return gxcommon.ErrInvalidArgument
	}
	return p.setCommState(d)
}

func (p *port) setParity(value gxcommon.Parity) error {
	d, err := p.getCommState()
	if err != nil {
		return err
	}
	d.Parity = byte(value)
	setParityCheck(d, d.Parity != 0)
	return p.setCommState(d)
}

func openPort(cfg *GXSerial) error {
	if strings.TrimSpace(cfg.Port) == "" {
		return errors.New("invalid serial port name")
	}

	cfg.s = port{}

	closing, err := windows.CreateEvent(nil, 1, 1, nil) // manual-reset=TRUE, initial=TRUE
	if err != nil {
		return fmt.Errorf("CreateEvent(closing) failed: %w", err)
	}
	cfg.s.closing = closing

	path := `\\.\` + cfg.Port
	h, err := windows.CreateFile(
		windows.StringToUTF16Ptr(path),
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		0,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_OVERLAPPED,
		0,
	)
	if err != nil {
		return errors.Join(fmt.Errorf("failed to open port %q: %w", cfg.Port, err), cfg.s.close())
	}
	cfg.s.h = h

	er, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return errors.Join(fmt.Errorf("CreateEvent(read) failed: %w", err), cfg.s.close())
	}
	cfg.s.ovRead.HEvent = er

	ew, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return errors.Join(fmt.Errorf("CreateEvent(write) failed: %w", err), cfg.s.close())
	}
	cfg.s.ovWrite.HEvent = ew

	if err := windows.ResetEvent(cfg.s.closing); err != nil {
		return errors.Join(fmt.Errorf("ResetEvent(closing) failed: %w", err), cfg.s.close())
	}

	if err := cfg.s.updateSettings(cfg); err != nil {
		return errors.Join(fmt.Errorf("failed to update serial port settings: %w", err), cfg.s.close())
	}

	if err := windows.PurgeComm(cfg.s.h,
		windows.PURGE_TXCLEAR|windows.PURGE_TXABORT|windows.PURGE_RXCLEAR|windows.PURGE_RXABORT,
	); err != nil {
		return errors.Join(fmt.Errorf("PurgeComm failed: %w", err), cfg.s.close())
	}

	return nil
}

// ClearCommError + COMSTAT.cbOutQue / cbInQue
func (p *port) getBytesToWrite() (int, error) {
	if !p.isOpen() {
		return 0, errors.New("serial port is not open")
	}
	var flags uint32
	var st windows.ComStat
	if err := windows.ClearCommError(p.h, &flags, &st); err != nil {
		_ = p.close()
		return 0, fmt.Errorf("getBytesToWrite failed: %w", err)
	}
	return int(st.CBOutQue), nil
}

func (p *port) getBytesToRead() (int, error) {
	if !p.isOpen() {
		return 0, errors.New("serial port is not open")
	}
	var flags uint32
	var st windows.ComStat
	if err := windows.ClearCommError(p.h, &flags, &st); err != nil {
		if err != windows.ERROR_INVALID_HANDLE {
			_ = p.close()
			return 0, fmt.Errorf("getBytesToRead failed: %w", err)
		}
		return 0, nil
	}
	return int(st.CBInQue), nil
}

func (p *port) interrupt() { _ = windows.SetEvent(p.closing) }

func (p *port) read() ([]byte, error) {
	count, err := p.getBytesToRead()
	if err != nil {
		return nil, err
	}
	buf := make([]byte, min(max(count, 1), 65536))
	n, err := p.transfer(context.Background(), buf, &p.ovRead, windows.ReadFile)
	return buf[:n], err
}

func (p *port) writeContext(ctx context.Context, b []byte) (int, error) {
	return p.transfer(ctx, b, &p.ovWrite, windows.WriteFile)
}

// Drain the overlapped request before reusing its event or releasing its buffer.
func (p *port) transfer(ctx context.Context, b []byte, op *windows.Overlapped, start func(windows.Handle, []byte, *uint32, *windows.Overlapped) error) (int, error) {
	defer runtime.KeepAlive(b)
	var n uint32
	*op = windows.Overlapped{HEvent: op.HEvent}
	if err := windows.ResetEvent(op.HEvent); err != nil {
		return 0, err
	}
	err := start(p.h, b, &n, op)
	if !errors.Is(err, windows.ERROR_IO_PENDING) {
		return int(n), err
	}
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { _ = windows.CancelIoEx(p.h, op); close(done) })
	idx, waitErr := windows.WaitForMultipleObjects([]windows.Handle{p.closing, op.HEvent}, false, windows.INFINITE)
	if waitErr != nil || idx == windows.WAIT_OBJECT_0 {
		_ = windows.CancelIoEx(p.h, op)
	}
	err = windows.GetOverlappedResult(p.h, op, &n, true)
	if !stop() {
		<-done
	}
	if waitErr != nil {
		return int(n), waitErr
	}
	if err != nil && ctx.Err() != nil {
		return int(n), ctx.Err()
	}
	return int(n), err
}

func (p *port) close() error {
	if p == nil {
		return nil
	}
	if p.closing != 0 {
		_ = windows.SetEvent(p.closing)
	}
	if p.h != 0 && p.h != windows.InvalidHandle {
		_ = windows.CancelIoEx(p.h, nil)
	}

	if p.ovRead.HEvent != 0 {
		_ = windows.CloseHandle(p.ovRead.HEvent)
		p.ovRead.HEvent = 0
	}
	if p.ovWrite.HEvent != 0 {
		_ = windows.CloseHandle(p.ovWrite.HEvent)
		p.ovWrite.HEvent = 0
	}
	if p.h != 0 {
		_ = windows.CloseHandle(p.h)
		p.h = 0
	}
	if p.closing != 0 {
		_ = windows.CloseHandle(p.closing)
		p.closing = 0
	}
	return nil
}

func baudRates() []int {
	return []int{300, 600, 1200, 2400, 4800, 9600, 14400, 19200, 38400, 56000, 57600, 115200, 128000, 230400, 256000, 460800, 921600}
}
func probePort(name string) bool {
	path, err := windows.UTF16PtrFromString(`\\.\` + name)
	if err != nil {
		return false
	}
	h, err := windows.CreateFile(path, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return false
	}
	_, err = (&port{h: h}).getCommState()
	closeErr := windows.CloseHandle(h)
	return err == nil && closeErr == nil
}
func (p *port) line(dtr, on bool) error {
	cmd := uint32(windows.CLRRTS)
	if dtr {
		cmd = windows.CLRDTR
		if on {
			cmd = windows.SETDTR
		}
	} else if on {
		cmd = windows.SETRTS
	}
	return windows.EscapeCommFunction(p.h, cmd)
}
func (p *port) signal(index int) (bool, error) {
	var bits uint32
	err := windows.GetCommModemStatus(p.h, &bits)
	return bits&[]uint32{0x10, 0x20, 0x80}[index] != 0, err
}
func (p *port) flush(input bool) error {
	if input {
		return windows.PurgeComm(p.h, windows.PURGE_RXCLEAR)
	}
	return windows.PurgeComm(p.h, windows.PURGE_TXCLEAR)
}
func (p *port) enableRS485() error {
	d, err := p.getCommState()
	if err != nil {
		return err
	}
	setRtsControl(d, 3) // RTS_CONTROL_TOGGLE
	return p.setCommState(d)
}
