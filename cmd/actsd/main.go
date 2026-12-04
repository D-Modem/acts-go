// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

// Command actsd is an ACTS (Automated Computer Time Service) server for
// dial-up callers. It runs behind app_dmodem, the Asterisk module of
// D-Modem: as a program for each call (mode = exec), or as one server for
// all calls on a unix or TCP socket (mode = unix or tcp).
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/D-Modem/acts-go/internal/config"
	"github.com/D-Modem/acts-go/internal/server"
	"github.com/D-Modem/acts-go/internal/timecode"
)

// version is the version of actsd. The build can set it with -ldflags.
var version = "dev"

// settings is the configuration of actsd after the file and the flags.
type settings struct {
	opts          server.Options
	slowRate      int
	listen        string
	header        bool
	headerTimeout time.Duration
	socketMode    os.FileMode
	socketGroup   string
	maxSessions   int
	leapFile      string
	leapSetting   string
}

// load reads the configuration file (if path is not empty) and gives the
// settings. It gives an error for a value that is not valid.
func load(path string) (*settings, error) {
	f := config.Empty()
	if path != "" {
		var err error
		if f, err = config.Load(path); err != nil {
			return nil, err
		}
	}
	for _, sec := range f.Sections() {
		if sec != "" && sec != "server" && sec != "timecode" {
			return nil, fmt.Errorf("%s: unknown section [%s]", path, sec)
		}
	}
	if err := f.Unknown("server", "listen", "header", "header_timeout", "socket_mode", "socket_group", "max_sessions"); err != nil {
		return nil, err
	}
	if err := f.Unknown("timecode", "label", "title", "help", "dut1", "dst", "leap", "leap_file",
		"advance", "echoes", "tolerance", "max_call", "rate", "slow_rate"); err != nil {
		return nil, err
	}
	s := &settings{opts: server.Defaults(timecode.Full)}
	var err error
	errs := func(e error) {
		if e != nil && err == nil {
			err = e
		}
	}
	o := &s.opts
	s.listen = f.String("server", "listen", "/run/actsd/actsd.sock")
	s.header, err = f.Bool("server", "header", true)
	var e error
	s.headerTimeout, e = f.Seconds("server", "header_timeout", 10*time.Second)
	errs(e)
	mode := f.String("server", "socket_mode", "0660")
	if m, perr := strconv.ParseUint(mode, 8, 32); perr == nil {
		s.socketMode = os.FileMode(m)
	} else {
		errs(fmt.Errorf("[server] socket_mode: %q is not an octal mode", mode))
	}
	s.socketGroup = f.String("server", "socket_group", "")
	s.maxSessions, e = f.Int("server", "max_sessions", 16)
	errs(e)

	o.Label = f.String("timecode", "label", timecode.DefaultLabel)
	if t := f.String("timecode", "title", ""); t != "" {
		o.Title = strings.Split(t, "|")
	}
	o.Help, e = f.Bool("timecode", "help", true)
	errs(e)
	o.DUT1, e = f.Float("timecode", "dut1", 0)
	errs(e)
	if o.DUT1 < -0.9 || o.DUT1 > 0.9 {
		errs(fmt.Errorf("[timecode] dut1: %v is not between -0.9 and 0.9", o.DUT1))
	}
	o.DST, e = timecode.ParseDSTRule(f.String("timecode", "dst", "us"))
	errs(e)
	s.leapSetting = strings.ToLower(f.String("timecode", "leap", "auto"))
	switch s.leapSetting {
	case "auto":
		o.LeapFlag = -1
	case "0", "1", "2":
		o.LeapFlag = int(s.leapSetting[0] - '0')
	default:
		errs(fmt.Errorf("[timecode] leap: %q is not auto, 0, 1 or 2", s.leapSetting))
	}
	s.leapFile = f.String("timecode", "leap_file", timecode.DefaultLeapFile)
	o.NominalAdvance, e = f.Milliseconds("timecode", "advance", o.NominalAdvance)
	errs(e)
	o.Echoes, e = f.Int("timecode", "echoes", o.Echoes)
	errs(e)
	o.Tolerance, e = f.Milliseconds("timecode", "tolerance", o.Tolerance)
	errs(e)
	o.MaxCall, e = f.Seconds("timecode", "max_call", o.MaxCall)
	errs(e)
	o.Rate, e = f.Int("timecode", "rate", o.Rate)
	errs(e)
	s.slowRate, e = f.Int("timecode", "slow_rate", 300)
	errs(e)
	if err != nil {
		return nil, err
	}
	return s, nil
}

// loadLeap reads the leap second table if the flag is automatic. A table
// that is not there or is out of date gives a warning, and the flag is 0.
func (s *settings) loadLeap(logger *log.Logger) {
	if s.opts.LeapFlag >= 0 || s.leapFile == "" {
		return
	}
	t, err := timecode.LoadLeapFile(s.leapFile)
	if err != nil {
		logger.Printf("warning: leap seconds: %v (the leap second flag is 0)", err)
		return
	}
	if t.Expires != 0 && time.Now().Unix() > t.Expires {
		logger.Printf("warning: leap seconds: %s expired on %s", s.leapFile,
			time.Unix(t.Expires, 0).UTC().Format("2006-01-02"))
	}
	s.opts.Leap = t
}

// main reads the flags and the configuration, then serves one call on
// standard input and output, or serves calls on a socket (-serve).
func main() {
	cfgPath := flag.String("config", "", "the configuration `file`")
	serve := flag.Bool("serve", false, "serve calls on a socket ([server] listen) in place of one call on standard input and output")
	listen := flag.String("listen", "", "the `address` for -serve: a unix socket path, unix:PATH or tcp:HOST:PORT")
	rate := flag.String("rate", "", "the bit/s of the call (in place of DMODEM_RATE), for example 1200 or 300")
	maxCall := flag.Duration("max-call", 0, "the longest time of a call (default 55s)")
	check := flag.Bool("check", false, "check the configuration, then exit")
	verbose := flag.Bool("v", false, "write a record of each call to standard error")
	showVersion := flag.Bool("version", false, "show the version, then exit")
	flag.Parse()
	if *showVersion {
		fmt.Println("actsd", version)
		return
	}
	s, err := load(*cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "actsd:", err)
		os.Exit(2)
	}
	if *listen != "" {
		s.listen = *listen
	}
	if *maxCall > 0 {
		s.opts.MaxCall = *maxCall
	}
	logger := log.New(io.Discard, "actsd: ", log.LstdFlags|log.Lmicroseconds)
	if *verbose || *serve || *check {
		logger.SetOutput(os.Stderr)
	}
	s.loadLeap(logger)
	if *check {
		fmt.Printf("configuration is correct: listen %s, max_call %v, label %s\n", s.listen, s.opts.MaxCall, s.opts.Label)
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if *serve {
		srv := &server.Server{
			Options:       s.opts,
			SlowRate:      s.slowRate,
			Header:        s.header,
			HeaderTimeout: s.headerTimeout,
			MaxSessions:   s.maxSessions,
			Log:           logger,
		}
		l, err := server.Listen(s.listen, s.socketMode, s.socketGroup)
		if err != nil {
			logger.Fatalf("listen: %v", err)
		}
		logger.Printf("version %s, listening on %s", version, s.listen)
		if err := srv.Serve(ctx, l); err != nil {
			logger.Fatalf("serve: %v", err)
		}
		return
	}

	// One call on standard input and output (app_dmodem mode = exec).
	h := server.HeaderFromEnv()
	if *rate != "" {
		h["DMODEM_RATE"] = *rate
	}
	o := server.ForCall(s.opts, h, s.slowRate)
	if *verbose {
		o.Log = logger
	}
	restore := server.MakeRaw(int(os.Stdin.Fd()))
	defer restore()
	signal.Ignore(syscall.SIGPIPE)
	res := server.Run(ctx, os.Stdin, os.Stdout, nil, o)
	if res.End == "write" {
		restore()
		os.Exit(1)
	}
}
