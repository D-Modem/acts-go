# The ACTS time code

This page describes the time code that actsd sends and that acts
receives. The format is the format of the NIST Automated Computer Time
Service. The original description from NIST is in
[nist/nistime.fmt](nist/nistime.fmt).

## The call

1. The modems connect.
2. actsd sends the title lines, the help prompt and two lines of column
   headings.
3. After a minimum of one second, actsd sends one line of the time code
   at the start of each second (each two seconds at 300 bit/s).
4. After `max_call` seconds (default 55), actsd ends the call.

The caller can send `?`. Then actsd sends the help text after the next
line.

## The full format (1200 bit/s and faster)

```
                        D  L D
MJD   YR MO DA HH MM SS ST S UT1 msADV           OTM
61378 26-12-04 04:07:30 00 0 +.0 045.0 UTC(NIST) *
```

| Field | Example | Description |
| --- | --- | --- |
| MJD | `61378` | The Modified Julian Date: the days from 1858-11-17. Five digits. |
| YR-MO-DA | `26-12-04` | The date (UTC). The year has two digits. |
| HH:MM:SS | `04:07:30` | The time (UTC). The time is correct when the on-time marker arrives. |
| ST | `00` | The daylight saving time code. Refer to [the DST code](#the-dst-code). |
| L | `0` | The leap second flag: `0` no leap second at the end of this month, `1` a second is added (23:59:60), `2` a second is deleted. |
| UT1 | `+.0` | UT1 - UTC, in steps of 0.1 second. |
| msADV | `045.0` | The number of milliseconds that the on-time marker goes out early. |
| UTC(NIST) | `UTC(NIST)` | The label of the time scale. |
| OTM | `*` | The on-time marker. Refer to [the on-time marker](#the-on-time-marker). |

Each line starts with CR LF, and the on-time marker is the last
character of the line. Thus the on-time marker is the first character
that comes after the text of the line.

## The slow format (300 bit/s)

```
26-12-04 04:07:36 00 0 045.0 UTC(NIST) *
```

The slow format has no MJD and no UT1. One line comes each two seconds,
on the even seconds. actsd uses the slow format if the rate of the call
(`DMODEM_RATE`) is `slow_rate` (default 300) or less.

## The on-time marker

The time in a line is correct at the time that the on-time marker
arrives at the caller. The marker must go out early, because the line
has a delay.

1. At the start of a call, the marker is `*`. It goes out 45 ms early
   (the `advance` option). msADV is `045.0`.
2. The caller can send each marker back (an echo). actsd records the
   time from the marker to its echo (the round trip time). Half of this
   time is the one-way delay.
3. When `echoes` (default 4) consecutive one-way delays agree within
   `tolerance` (default 10 ms), actsd sends the marker early by their
   mean delay. The marker becomes `#`, and msADV gives the new advance.
4. If the caller does not echo a marker, the count of consecutive
   echoes starts again. After the change to `#`, the marker stays `#`.

The measurement is correct only if the delay is the same in the two
directions. On a SIP line, the jitter buffers of the modems and of the
PBX add a delay. This delay is usually the same in the two directions.

## The DST code

The DST code follows the rule of the United States (`dst = us`): daylight
saving time starts on the second Sunday of March and stops on the first
Sunday of November. The code changes at 00:00 UTC.

| Code | Meaning |
| --- | --- |
| `00` | Standard time. |
| `50` | Daylight saving time. |
| `99` to `51` | Standard time. Daylight saving time starts in (code - 51) days. `51` is the day of the change. |
| `49` to `01` | Daylight saving time. Standard time starts in (code - 1) days. `01` is the day of the change. |

With `dst = none`, the code is always `00`.

## The leap second flag

With `leap = auto`, actsd reads the leap seconds from
`/usr/share/zoneinfo/leap-seconds.list` (the `tzdata` package). The flag
is `1` (or `2`) for all of the month that ends with the leap second.
Keep this file up to date. actsd gives a warning when the file has
expired. You can also set the flag with `leap = 0`, `1` or `2`.

actsd does not send a line for 23:59:60. The clock of the server
decides how the leap second occurs.

## The accuracy of actsd

actsd sends the time of the clock of the server. Keep this clock on NTP
(chrony or ntpd). The scheduler of the operating system adds a small
error, usually less than 1 ms.
