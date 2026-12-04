# Building, installing and testing

## Requirements

- Go 1.22 or later.
- Linux for all functions. On macOS and FreeBSD, actsd operates, and acts
  operates without DTR and without changes to the clock.

The module uses `golang.org/x/sys` and `golang.org/x/term` only.

## make

| Command | Result |
| --- | --- |
| `make` | Build `actsd` and `acts`. |
| `make actsd`, `make acts` | Build one program. |
| `make test` | Run `go vet` and the tests. |
| `make install` | Install the two programs into `$(BINDIR)` (default `/usr/local/bin`), the configuration samples into `$(CONF_DIR)` (default `/etc/acts`) and `actsd.service` into `$(SYSTEMD_UNIT_DIR)`. |
| `make install actsd` | Install only actsd, its configuration and its unit. |
| `make clean` | Remove the programs. |

`make install` does not replace configuration files or units that are
already there. `DESTDIR` is supported.

For a static build that operates on all Linux machines of the same
architecture, set `CGO_ENABLED=0`.

## The tests

`make test` runs these tests:

| Package | Tests |
| --- | --- |
| `internal/timecode` | The calendar, the format and the parser (with the example of NIST), the DST codes of 2026 and the leap second flag. |
| `internal/server` | Sessions on a socket pair: with echoes (the `#` marker), without echoes, the slow format and the help text. `-serve` with the header, with the handoff of a line (`SCM_RIGHTS`) and with too many calls. |
| `internal/client` | The median of the samples and the record file. |
| `internal/e2e` | acts dials a fake modem on a pty (as `/dev/ttyDM0`), receives the time code from actsd, and checks that the offset is less than 20 ms. Also `BUSY`. Linux only. |
| `internal/config` | The configuration files. |

The tests of a session take some seconds, because the time code comes
once each second.

## The layout of the source

| Path | Contents |
| --- | --- |
| `cmd/actsd` | The server program. |
| `cmd/acts` | The client program. |
| `internal/timecode` | The time code: the calendar, the DST code, the leap seconds, the format and the parser. |
| `internal/server` | The session of one call, the header of app_dmodem, the handoff and the socket server. |
| `internal/client` | The modem (AT commands, serial port), the reception of the time code and the changes to the clock. |
| `internal/config` | The INI parser. |
| `samples` | The configuration files, the systemd unit and the dialplan. |
