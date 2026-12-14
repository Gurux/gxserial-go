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

// Command example demonstrates basic usage of the gxserial package for
// sending and receiving a short message over a serial port.  It is invoked with
// command line flags to specify port, baud rate, parity, etc.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/Gurux/gxcommon-go/v2"
	"github.com/Gurux/gxserial-go/v2"
	"golang.org/x/text/language"
)

var (
	port     = flag.String("S", "", "Port name")
	baudRate = flag.Int("b", 9600, "Baud rate")
	dataBits = flag.Int("d", 8, "DataBits (5, 6, 7, 8)")
	parity   = flag.String("p", "None", "Parity (None, Odd, Even, Mark, Space)")
	message  = flag.String("m", "", "Send message")
	t        = flag.String("t", "", "Trace level.")
	w        = flag.Int("w", 1000, "WaitTime in milliseconds.")
	lang     = flag.String("lang", "", "Used language.")
)

func main() {
	flag.Parse()
	if *port == "" || *message == "" {
		flag.PrintDefaults()
		return
	}

	//Used language.
	if *lang != "" {
		tag, err := language.Parse(*lang)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error parsing language:", err)
			return
		}
		gxcommon.SetLanguage(tag)
	} else {
		gxcommon.SetLanguage(gxcommon.CurrentLanguage())
	}

	br := gxcommon.BaudRate(*baudRate)
	Parity, err := gxcommon.ParseParity(*parity)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error parsing parity:", err)
		return
	}

	media := gxserial.NewGXSerial(*port, br, *dataBits, Parity, gxcommon.StopBitsOne)
	media.SetOnError(func(m gxcommon.Media, err error) {
		// log/handle error
		fmt.Fprintln(os.Stderr, "error:", err)
	})

	media.SetOnReceived(func(m gxcommon.Media, e gxcommon.ReceiveEventArgs) {
		fmt.Printf("Async data: %s\n", e.String())
	})

	media.SetOnMediaStateChange(func(m gxcommon.Media, e gxcommon.MediaStateEventArgs) {
		fmt.Printf("Media state change : %s\n", e.State().String())
	})

	media.SetOnTrace(func(m gxcommon.Media, e gxcommon.TraceEventArgs) {
		fmt.Printf("Trace: %s\n", e.String())
	})

	err = media.Validate()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return
	}

	if *t != "" {
		tl, err := gxcommon.ParseTraceLevel(*t)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return
		}
		err = media.SetTrace(tl)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return
		}
	}
	if *t == "" {
		fmt.Printf("Trace level, %s!\n", *t)
	}
	fmt.Printf("Serial port: %s\n", *port)
	fmt.Printf("Message: '%s'\n", *message)
	fmt.Printf("Trace level %s\n", media.Trace().String())
	err = media.Open()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error returned:", err)
		ret, err := gxserial.PortNames()
		if err != nil {
			fmt.Fprintln(os.Stderr, "Failed to get available serial ports: ", err)
			return
		}
		fmt.Fprintln(os.Stderr, "Available serial ports: "+strings.Join(ret, ", "))
		return
	}
	//Close the connection.
	defer func() {
		if err := media.Close(); err != nil {
			fmt.Fprintln(os.Stderr, "close failed:", err)
		}
		fmt.Printf("Exit\n")
	}()

	// Enable buffering before sending so fast replies are retained.
	func() {
		scope := media.BeginSynchronous()
		defer func() {
			if err := scope.Close(); err != nil {
				fmt.Fprintln(os.Stderr, "closing synchronous scope failed:", err)
			}
		}()
		err = media.Send(*message+"\n", "")
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return
		}
		r := gxcommon.NewReceiveParameters[string]()
		r.EOP = "\n"
		r.WaitTime = *w
		r.Count = 0
		ret, err := media.Receive(r)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error returned:", err)
			return
		}
		if ret {
			fmt.Printf("Sync data: %s\n", r.Reply)
		} else {
			fmt.Printf("No reply data.\n")
		}
	}()
}
