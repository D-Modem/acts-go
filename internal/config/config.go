// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

// Package config reads INI configuration files: [section] lines and
// name = value lines. Names are not case-sensitive, and '-' and '_' are the
// same. Lines that start with ';' or '#' are comments.
package config

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// File is a configuration file: the values of each section.
type File struct {
	sections map[string]map[string]string
	// lines keeps the line number of each value, for error messages.
	lines map[string]int
	path  string
}

// key gives the normal form of a section or option name.
func key(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "-", "_")
}

// Parse reads a configuration from r. name is the file name in errors.
func Parse(r io.Reader, name string) (*File, error) {
	f := &File{sections: map[string]map[string]string{}, lines: map[string]int{}, path: name}
	sc := bufio.NewScanner(r)
	section := ""
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == ';' || line[0] == '#' {
			continue
		}
		if line[0] == '[' {
			if !strings.HasSuffix(line, "]") {
				return nil, fmt.Errorf("%s:%d: no ] after the section name", name, n)
			}
			section = key(line[1 : len(line)-1])
			if f.sections[section] == nil {
				f.sections[section] = map[string]string{}
			}
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%s:%d: no = in %q", name, n, line)
		}
		if f.sections[section] == nil {
			f.sections[section] = map[string]string{}
		}
		k = key(k)
		f.sections[section][k] = unquote(strings.TrimSpace(v))
		f.lines[section+"."+k] = n
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return f, nil
}

// unquote removes double quotes around a value, if there are quotes.
func unquote(v string) string {
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		if s, err := strconv.Unquote(v); err == nil {
			return s
		}
	}
	return v
}

// Load reads a configuration file.
func Load(path string) (*File, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	return Parse(fh, path)
}

// Empty gives a configuration with no values.
func Empty() *File {
	return &File{sections: map[string]map[string]string{}, lines: map[string]int{}}
}

// Has gives true if the section has the option.
func (f *File) Has(section, name string) bool {
	_, ok := f.sections[key(section)][key(name)]
	return ok
}

// Keys gives the option names of a section.
func (f *File) Keys(section string) []string {
	var out []string
	for k := range f.sections[key(section)] {
		out = append(out, k)
	}
	return out
}

// Sections gives the section names of the file.
func (f *File) Sections() []string {
	var out []string
	for k := range f.sections {
		out = append(out, k)
	}
	return out
}

// errorf gives an error that names the file and the line of an option.
func (f *File) errorf(section, name, format string, a ...any) error {
	where := f.path
	if n := f.lines[key(section)+"."+key(name)]; n > 0 {
		where = fmt.Sprintf("%s:%d", f.path, n)
	}
	return fmt.Errorf("%s: [%s] %s: %s", where, key(section), key(name), fmt.Sprintf(format, a...))
}

// String gives the value of an option, or def if the option is not there.
func (f *File) String(section, name, def string) string {
	if v, ok := f.sections[key(section)][key(name)]; ok {
		return v
	}
	return def
}

// Bool gives the value of a yes/no option, or def if it is not there.
func (f *File) Bool(section, name string, def bool) (bool, error) {
	v, ok := f.sections[key(section)][key(name)]
	if !ok {
		return def, nil
	}
	switch strings.ToLower(v) {
	case "yes", "y", "true", "on", "1":
		return true, nil
	case "no", "n", "false", "off", "0":
		return false, nil
	}
	return def, f.errorf(section, name, "%q is not yes or no", v)
}

// Int gives the value of an integer option, or def if it is not there.
func (f *File) Int(section, name string, def int) (int, error) {
	v, ok := f.sections[key(section)][key(name)]
	if !ok {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def, f.errorf(section, name, "%q is not an integer", v)
	}
	return n, nil
}

// Float gives the value of a decimal option, or def if it is not there.
func (f *File) Float(section, name string, def float64) (float64, error) {
	v, ok := f.sections[key(section)][key(name)]
	if !ok {
		return def, nil
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def, f.errorf(section, name, "%q is not a number", v)
	}
	return n, nil
}

// Seconds gives the value of an option in seconds (a decimal number), or
// def if it is not there.
func (f *File) Seconds(section, name string, def time.Duration) (time.Duration, error) {
	v, ok := f.sections[key(section)][key(name)]
	if !ok {
		return def, nil
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || n < 0 {
		return def, f.errorf(section, name, "%q is not a number of seconds", v)
	}
	return time.Duration(n * float64(time.Second)), nil
}

// Milliseconds gives the value of an option in milliseconds (a decimal
// number), or def if it is not there.
func (f *File) Milliseconds(section, name string, def time.Duration) (time.Duration, error) {
	v, ok := f.sections[key(section)][key(name)]
	if !ok {
		return def, nil
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || n < 0 {
		return def, f.errorf(section, name, "%q is not a number of milliseconds", v)
	}
	return time.Duration(n * float64(time.Millisecond)), nil
}

// Unknown gives an error for the first option of a section that is not
// in known, or nil.
func (f *File) Unknown(section string, known ...string) error {
	ok := map[string]bool{}
	for _, k := range known {
		ok[key(k)] = true
	}
	for k := range f.sections[key(section)] {
		if !ok[k] {
			return f.errorf(section, k, "unknown option")
		}
	}
	return nil
}
