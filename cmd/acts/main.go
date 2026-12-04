// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

// Command acts calls an ACTS (Automated Computer Time Service) time
// service, finds the offset of the local clock and, if you tell it to,
// changes the clock. It dials through a modem (for example /dev/ttyDM0 of
// D-Modem) or connects directly to actsd on a socket.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/D-Modem/acts-go/internal/client"
	"github.com/D-Modem/acts-go/internal/config"
)

// version is the version of acts. The build can set it with -ldflags.
var version = "dev"

// DefaultNumber is the telephone number of the NIST ACTS service in
// Boulder, Colorado, in the form for a modem in the United States.
const DefaultNumber = "13034944774"

// options is the settings of acts after the file and the flags.
type options struct {
	device         string
	speed          int
	number         string
	init           string
	pulse          bool
	connect        string
	header         bool
	rate           string
	noDial         bool
	echo           bool
	samples        int
	maxLines       int
	retries        int
	retryDelay     time.Duration
	connectTimeout time.Duration
	step           bool
	slew           bool
	record         string
	quiet          bool
	verbose        bool
}

// fromConfig sets the defaults of the options from the [client] section of
// a configuration file. Flags on the command line change them later.
func fromConfig(path string, o *options) error {
	f, err := config.Load(path)
	if err != nil {
		return err
	}
	if err := f.Unknown("client", "device", "speed", "number", "init", "pulse", "connect", "header",
		"rate", "echo", "samples", "max_lines", "retries", "retry_delay", "connect_timeout", "record"); err != nil {
		return err
	}
	var errs []error
	keep := func(e error) {
		if e != nil {
			errs = append(errs, e)
		}
	}
	o.device = f.String("client", "device", o.device)
	o.number = f.String("client", "number", o.number)
	o.init = f.String("client", "init", o.init)
	o.connect = f.String("client", "connect", o.connect)
	o.rate = f.String("client", "rate", o.rate)
	o.record = f.String("client", "record", o.record)
	o.speed, err = f.Int("client", "speed", o.speed)
	keep(err)
	o.pulse, err = f.Bool("client", "pulse", o.pulse)
	keep(err)
	o.header, err = f.Bool("client", "header", o.header)
	keep(err)
	o.echo, err = f.Bool("client", "echo", o.echo)
	keep(err)
	o.samples, err = f.Int("client", "samples", o.samples)
	keep(err)
	o.maxLines, err = f.Int("client", "max_lines", o.maxLines)
	keep(err)
	o.retries, err = f.Int("client", "retries", o.retries)
	keep(err)
	o.retryDelay, err = f.Seconds("client", "retry_delay", o.retryDelay)
	keep(err)
	o.connectTimeout, err = f.Seconds("client", "connect_timeout", o.connectTimeout)
	keep(err)
	return errors.Join(errs...)
}

// configPath finds -config in the arguments before the flags are parsed,
// so that the file gives the defaults and the flags change them.
func configPath(args []string) string {
	for i, a := range args {
		a = strings.TrimLeft(a, "-")
		if v, ok := strings.CutPrefix(a, "config="); ok {
			return v
		}
		if a == "config" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// main parses the options, calls the time service and gives the result.
func main() {
	o := options{
		device:         "/dev/ttyDM0",
		speed:          115200,
		number:         DefaultNumber,
		init:           strings.Join(client.DefaultInit, "|"),
		echo:           true,
		samples:        6,
		maxLines:       40,
		retryDelay:     30 * time.Second,
		connectTimeout: 90 * time.Second,
	}
	if p := configPath(os.Args[1:]); p != "" {
		if err := fromConfig(p, &o); err != nil {
			fmt.Fprintln(os.Stderr, "acts:", err)
			os.Exit(2)
		}
	}
	flag.String("config", "", "a configuration `file` with a [client] section (flags change its values)")
	flag.StringVar(&o.device, "device", o.device, "the modem: a serial port or the pty of dmodemd")
	flag.IntVar(&o.speed, "speed", o.speed, "the bit/s of the serial port (0: do not change)")
	flag.StringVar(&o.number, "number", o.number, "the telephone number to dial, or a full dial command that starts with AT")
	flag.StringVar(&o.init, "init", o.init, "the AT command lines before the dial command, with | between them")
	flag.BoolVar(&o.pulse, "pulse", o.pulse, "dial with ATDP in place of ATDT")
	flag.StringVar(&o.connect, "connect", o.connect, "connect directly to tcp:HOST:PORT or unix:PATH in place of a modem")
	flag.BoolVar(&o.header, "header", o.header, "with -connect: send a header first, as app_dmodem does (for actsd -serve with header = yes)")
	flag.StringVar(&o.rate, "rate", o.rate, "with -header: the DMODEM_RATE to send (for example 300 for the slow format)")
	flag.BoolVar(&o.noDial, "no-dial", o.noDial, "the modem is already connected: do not send AT commands")
	noEcho := flag.Bool("no-echo", !o.echo, "do not echo the on-time markers (the service does not measure the line delay)")
	flag.IntVar(&o.samples, "samples", o.samples, "the number of good lines to collect")
	flag.IntVar(&o.maxLines, "max-lines", o.maxLines, "the largest number of lines to read")
	flag.IntVar(&o.retries, "retries", o.retries, "the number of times to dial again after BUSY, NO ANSWER or NO CARRIER")
	flag.DurationVar(&o.retryDelay, "retry-delay", o.retryDelay, "the time between two tries")
	flag.DurationVar(&o.connectTimeout, "connect-timeout", o.connectTimeout, "the time to wait for CONNECT")
	flag.BoolVar(&o.step, "set", false, "change the system clock at once by the offset (necessary: root or CAP_SYS_TIME)")
	flag.BoolVar(&o.slew, "slew", false, "change the system clock slowly by the offset (necessary: root or CAP_SYS_TIME)")
	flag.StringVar(&o.record, "record", o.record, "add the result to this `file`, and show the drift since the last result")
	flag.BoolVar(&o.quiet, "q", false, "do not show the lines of the time code")
	flag.BoolVar(&o.verbose, "v", false, "show the AT commands and the responses of the modem")
	showVersion := flag.Bool("version", false, "show the version, then exit")
	flag.Parse()
	o.echo = !*noEcho
	if *showVersion {
		fmt.Println("acts", version)
		return
	}
	if o.step && o.slew {
		fmt.Fprintln(os.Stderr, "acts: use -set or -slew, not the two")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, o); err != nil {
		fmt.Fprintln(os.Stderr, "acts:", err)
		os.Exit(1)
	}
}

// trace shows the text to and from the modem on standard error.
func trace(dir, text string) {
	fmt.Fprintf(os.Stderr, "%s %s\n", dir, text)
}

// open gives the line to the time service: a socket (-connect) or the
// modem after CONNECT. It gives the bytes that came after CONNECT, and a
// function that ends the call.
func open(ctx context.Context, o options) (client.Line, []byte, func(), error) {
	if o.connect != "" {
		network, addr := "tcp", strings.TrimPrefix(o.connect, "tcp:")
		if rest, ok := strings.CutPrefix(o.connect, "unix:"); ok {
			network, addr = "unix", rest
		}
		var d net.Dialer
		c, err := d.DialContext(ctx, network, addr)
		if err != nil {
			return nil, nil, nil, err
		}
		if o.header {
			h := "DMODEM_CHANNEL=acts\n"
			if o.rate != "" {
				h += "DMODEM_RATE=" + o.rate + "\n"
			}
			h += fmt.Sprintf("DMODEM_CONNECTED=%d\n\n", time.Now().Unix())
			if _, err := c.Write([]byte(h)); err != nil {
				c.Close()
				return nil, nil, nil, err
			}
		}
		return c, nil, func() { c.Close() }, nil
	}
	f, err := client.OpenSerial(o.device, o.speed)
	if err != nil {
		return nil, nil, nil, err
	}
	var tr func(string, string)
	if o.verbose {
		tr = trace
	}
	if o.noDial {
		return f, nil, func() { f.Close() }, nil
	}
	dopts := client.DialOptions{
		Init:           strings.Split(o.init, "|"),
		Number:         o.number,
		Pulse:          o.pulse,
		ConnectTimeout: o.connectTimeout,
		Trace:          tr,
	}
	for try := 0; ; try++ {
		line, rest, err := client.Dial(ctx, f, dopts)
		if err == nil {
			if !o.quiet {
				fmt.Println(line)
			}
			return f, rest, func() { client.Hangup(f, tr); f.Close() }, nil
		}
		if !client.Retryable(err) || try >= o.retries {
			f.Close()
			return nil, nil, nil, err
		}
		fmt.Fprintf(os.Stderr, "acts: %v, dial again in %v\n", err, o.retryDelay)
		select {
		case <-ctx.Done():
			f.Close()
			return nil, nil, nil, ctx.Err()
		case <-time.After(o.retryDelay):
		}
	}
}

// run calls the service, shows the result and changes the clock if the
// options tell it to.
func run(ctx context.Context, o options) error {
	l, initial, hangup, err := open(ctx, o)
	if err != nil {
		return err
	}
	ropts := client.ReceiveOptions{Echo: o.echo, Samples: o.samples, MaxLines: o.maxLines}
	if !o.quiet {
		ropts.Lines = func(line string, _ time.Time) { fmt.Println(line) }
	}
	res, err := client.Receive(ctx, l, initial, ropts)
	hangup()
	if err != nil {
		return err
	}
	off := res.Offset
	state := "fast"
	if off > 0 {
		state = "slow"
	}
	fmt.Printf("offset %+.6f s: the local clock is %.1f ms %s (median of %d lines with %c)\n",
		off.Seconds(), math.Abs(float64(off)/float64(time.Millisecond)), state, res.Used, res.Marker)
	if res.Marker != '#' && o.echo {
		fmt.Println("the service did not measure the line delay: the offset includes the line delay")
	}
	set := "no"
	switch {
	case o.step:
		if err := client.StepClock(off); err != nil {
			return fmt.Errorf("set the clock: %w", err)
		}
		set = "step"
		fmt.Println("the clock is set")
	case o.slew:
		if err := client.SlewClock(off); err != nil {
			return fmt.Errorf("slew the clock: %w", err)
		}
		set = "slew"
		fmt.Println("the clock is adjusted slowly")
	}
	if o.record != "" {
		rec := client.Record{Time: time.Now().UTC(), Offset: off, Marker: res.Marker, Used: res.Used, Set: set}
		if prev, ok := client.LastRecord(o.record); ok {
			if ppm, ok := client.Drift(prev, rec); ok {
				fmt.Printf("drift since %s: %+.3f ppm\n", prev.Time.Format(time.RFC3339), ppm)
			}
		}
		if err := client.AppendRecord(o.record, rec); err != nil {
			return fmt.Errorf("record: %w", err)
		}
	}
	return nil
}
