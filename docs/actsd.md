# actsd: the server

actsd sends the ACTS time code to a caller. It runs behind `app_dmodem`,
the Asterisk module of [D-Modem](https://github.com/D-Modem/D-Modem), or
behind dmodem-ari. It runs in one of two ways:

- **One program for each call** (`mode = exec`). app_dmodem starts
  actsd on the pty of the call. actsd uses standard input and standard
  output.
- **One server for all calls** (`actsd -serve`, `mode = unix` or
  `mode = tcp`). actsd listens on a socket, and app_dmodem connects each
  call to it.

For the time code, refer to [protocol.md](protocol.md).

## One program for each call

```
; dmodem.conf
[acts]
mode = exec
command = exec /usr/local/bin/actsd -config /etc/acts/actsd.conf

; extensions.conf
exten => 4774,1,DModem(acts)
 same => n,Hangup()
```

actsd reads `DMODEM_RATE` from the environment. It uses the lower of the
two rates to select the format. actsd puts the pty in raw mode. When
actsd exits, the call ends.

The `-rate` option sets the rate in place of `DMODEM_RATE`. For example,
use `-rate 300` under a getty on a different modem.

## One server for all calls

Start `actsd -serve` (refer to `samples/actsd.service.sample`):

```
; actsd.conf
[server]
listen = /run/actsd/actsd.sock
socket_mode = 0660
socket_group = asterisk

; dmodem.conf
[acts]
mode = unix
path = /run/actsd/actsd.sock
header = yes
handoff = yes
```

With `header = yes`, app_dmodem sends the details of the call first
(`NAME=value` lines and an empty line). actsd reads `DMODEM_RATE` and
`DMODEM_CALLERID` from the header.

With `handoff = yes` also, app_dmodem gives the pty of the modem to actsd
with the header (`SCM_RIGHTS`). actsd sends the time code on the pty
itself, and no bytes go through the socket. This gives the most
accurate measurement of the line delay. When the session ends, actsd
sends `BYTES_FROM_CALLER=n` and `BYTES_TO_CALLER=n` on the connection,
then closes it. app_dmodem then ends the call.

Without `handoff`, actsd sends the time code on the connection.

Each call has its own session. If `max_sessions` calls are active, a new
caller gets `ALL LINES ARE BUSY. CALL AGAIN LATER.` and the call ends.

`listen` can also be `tcp:HOST:PORT`. Use `mode = tcp` in app_dmodem
for this socket.

## FreePBX

1. Build actsd and install it on the FreePBX machine (refer to
   [building.md](building.md)). A static build operates on all x86-64
   Linux machines:

       CGO_ENABLED=0 make actsd

2. Install the configuration and the systemd unit, then start actsd:

       sudo make install actsd
       sudo systemctl daemon-reload
       sudo systemctl enable --now actsd

   The unit runs actsd as a dynamic user in the `asterisk` group. Set
   `socket_group = asterisk` in `/etc/acts/actsd.conf`.

3. In **Applications > D-Modem**, add a profile. Set the data to go to a
   server on a unix socket, with the path `/run/actsd/actsd.sock`.
   Enable **Call details first** and **Hand over the line**.
4. Select the profile as the destination of an inbound route, or of a
   custom extension (refer to `samples/extensions.conf.sample`).

## Options on the command line

| Option | Description |
| --- | --- |
| `-config FILE` | The configuration file. Without it, actsd uses the defaults. |
| `-serve` | Serve calls on the socket of `[server] listen`. Without it, actsd serves one call on standard input and output. |
| `-listen ADDRESS` | The socket for `-serve`, in place of `[server] listen`. |
| `-rate N` | The rate of the call in bit/s, in place of `DMODEM_RATE`. |
| `-max-call DURATION` | The longest time of a call (for example `55s`), in place of `max_call`. |
| `-check` | Read the configuration, show errors, then exit. |
| `-v` | Write a record of each echo and of each call to standard error. With `-serve`, actsd always writes records of the calls. |
| `-version` | Show the version, then exit. |

## The configuration file

The file has the INI format. All of the options are in
`samples/actsd.conf.sample`, with their defaults.

### [server]

| Option | Default | Description |
| --- | --- | --- |
| `listen` | `/run/actsd/actsd.sock` | The socket for `-serve`: a path, `unix:PATH` or `tcp:HOST:PORT`. |
| `socket_mode` | `0660` | The mode of the unix socket. |
| `socket_group` | empty | The group of the unix socket. |
| `header` | `yes` | Read the header of app_dmodem first. |
| `header_timeout` | `10` | The seconds to wait for the header. |
| `max_sessions` | `16` | The largest number of calls at the same time. `0` is no limit. |

### [timecode]

| Option | Default | Description |
| --- | --- | --- |
| `title` | two lines | The lines at the start of the call, with `\|` between them. |
| `label` | `UTC(NIST)` | The label of the time scale. Clients expect `UTC(NIST)`. |
| `help` | `yes` | Send the help text when the caller sends `?`. |
| `dut1` | `0.0` | UT1 - UTC in seconds (-0.9 to 0.9). Refer to IERS Bulletin D. |
| `dst` | `us` | The DST code: `us` or `none`. |
| `leap` | `auto` | The leap second flag: `auto`, `0`, `1` or `2`. |
| `leap_file` | `/usr/share/zoneinfo/leap-seconds.list` | The leap second table for `leap = auto`. |
| `advance` | `45` | The advance of the `*` marker, in milliseconds. |
| `echoes` | `4` | The consecutive echoes that are necessary for the `#` marker. |
| `tolerance` | `10` | The largest difference between the delays of these echoes, in milliseconds. |
| `max_call` | `55` | The longest time of a call, in seconds. |
| `rate` | `1200` | The rate of a call if app_dmodem does not give it. |
| `slow_rate` | `300` | Calls at this rate or less get the slow format. |

## The clock of the server

actsd sends the time of the clock of the server. Keep this clock on NTP.
actsd does not change the clock.
