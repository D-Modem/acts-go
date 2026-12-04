# acts: the client

acts calls an ACTS time service. It reads the time code, echoes each
on-time marker and calculates the offset of the local clock. It can set
the clock, adjust the clock slowly or only show the offset.

```
$ acts -number 13034944774
CONNECT 33600/ARQ/V34/LAPM/V42BIS
61378 26-12-04 04:10:08 00 0 +.0 045.0 UTC(NIST) *
...
61378 26-12-04 04:10:15 00 0 +.0 012.4 UTC(NIST) #
offset +0.003120 s: the local clock is 3.1 ms slow (median of 6 lines with #)
```

## The destination

You select the destination with these options:

| Destination | Options | Example |
| --- | --- | --- |
| A number, through a modem | `-device` and `-number` | `acts -device /dev/ttyDM0 -number 13034944774` |
| A modem that is already connected | `-device` and `-no-dial` | `acts -device /dev/ttyS0 -no-dial` |
| actsd on a unix socket | `-connect unix:PATH` | `acts -connect unix:/run/actsd/actsd.sock -header` |
| actsd on a TCP socket | `-connect tcp:HOST:PORT` | `acts -connect tcp:time.example.net:4774` |

The default device is `/dev/ttyDM0`, the pty of dmodemd. The default
number is `13034944774`, the ACTS service of NIST in Boulder, Colorado.
If the number starts with `AT`, acts sends it as the full dial command.
For example: `-number "ATDT9,13034944774"`.

With `-connect`, no modem is used. If actsd reads a header
(`header = yes`), also use `-header`. `-rate` sets the `DMODEM_RATE` of
the header. For example, `-rate 300` gives the slow format.

## How acts calls with a modem

1. acts opens the device in raw mode at `-speed` bit/s (8 data bits, no
   parity, 1 stop bit).
2. It sends each line of `-init` and waits for `OK`. The default is
   `ATZ|ATE0 V1 Q0 X3`. `X3` lets the modem dial with no dial tone. A
   SIP line of D-Modem has no dial tone.
3. It sends `ATDT` and the number, and waits for `CONNECT` (for
   `-connect-timeout`, default 90 seconds). After `BUSY`, `NO ANSWER` or
   `NO CARRIER`, it dials again `-retries` times.
4. It reads the lines of the time code and echoes each on-time marker.
5. It stops after `-samples` good lines with the `#` marker, or after
   `-max-lines` lines, or when the service ends the call.
6. It drops DTR for one second. A pty has no DTR. Thus it also sends
   `+++` and `ATH0`.

A good line is a line that comes one period (one second, or two seconds
at 300 bit/s) after the line before it. This check stops a line with a
transmission error.

## The result

The offset is the time of the service minus the local time, when the
on-time marker arrives. A positive offset means that the local clock is
slow. acts uses the median of the good lines with the `#` marker. If no
line has `#`, it uses the lines with `*`. Then the offset includes the
delay of the line.

| Option | Description |
| --- | --- |
| (none) | Show the offset only. |
| `-set` | Add the offset to the system clock at once. |
| `-slew` | Add the offset to the system clock slowly (with `adjtimex`). |
| `-record FILE` | Add the result to the file, and show the drift of the clock since the last result, in parts per million. |

`-set` and `-slew` must have the `CAP_SYS_TIME` capability (for
example, root). They operate on Linux only.

## All options

| Option | Default | Description |
| --- | --- | --- |
| `-config FILE` | none | A configuration file with a `[client]` section. The flags change its values. Refer to `samples/acts.conf.sample`. |
| `-device PATH` | `/dev/ttyDM0` | The modem. |
| `-speed N` | `115200` | The bit/s of the serial port. `0` does not change it. |
| `-number TEXT` | `13034944774` | The number to dial, or a dial command. |
| `-init TEXT` | `ATZ\|ATE0 V1 Q0 X3` | The AT command lines before the dial command. |
| `-pulse` | no | Dial with `ATDP`. |
| `-connect ADDRESS` | none | Connect to `tcp:HOST:PORT` or `unix:PATH`. |
| `-header` | no | With `-connect`: send a header first. |
| `-rate TEXT` | none | With `-header`: the `DMODEM_RATE` to send. |
| `-no-dial` | no | Do not send AT commands. |
| `-no-echo` | no | Do not echo the on-time markers. |
| `-samples N` | `6` | The good lines to collect. |
| `-max-lines N` | `40` | The largest number of lines to read. |
| `-retries N` | `0` | The number of times to dial again. |
| `-retry-delay DURATION` | `30s` | The time between two tries. |
| `-connect-timeout DURATION` | `1m30s` | The time to wait for `CONNECT`. |
| `-set`, `-slew` | no | Change the clock. |
| `-record FILE` | none | The record file. |
| `-q` | no | Do not show the lines of the time code. |
| `-v` | no | Show the AT commands and the responses on standard error. |
| `-version` | | Show the version, then exit. |

acts exits with `0` if it found the offset, `1` if the call failed, and
`2` if an option is not correct.

## The record file

Each line of the record file has five fields: the time (UTC, RFC 3339),
the offset in seconds, the marker, the number of lines and the change to
the clock (`no`, `step` or `slew`).

```
2026-12-04T04:10:16.2Z +0.003120 # 6 step
```
