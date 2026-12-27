# acts-go

[![works with D-Modem](https://raw.githubusercontent.com/D-Modem/brand/main/badges/works-with-d-modem.svg)](https://github.com/D-Modem/D-Modem)

acts-go is a server and a client for the Automated Computer Time Service
(ACTS), the dial-up time service of NIST. It is written in Go.

- **actsd** is the server. A modem calls it through
  [D-Modem](https://github.com/D-Modem/D-Modem) (`app_dmodem` on Asterisk
  or FreePBX), and actsd sends the ACTS time code from the clock of the
  server. When the caller echoes the on-time marker, actsd measures the
  delay of the line and sends the marker early by that delay.
- **acts** is the client. It dials an ACTS service through a modem (for
  example `/dev/ttyDM0` of dmodemd) or connects directly to actsd. It
  echoes the on-time markers, shows the offset of the local clock and
  can set the clock.

## Quick start

You must have Go 1.22 or later.

```
make                                    # actsd and acts
make test                               # the tests
sudo make install                       # into /usr/local/bin, the samples into /etc/acts
acts -device /dev/ttyDM0 -number 13034944774   # call NIST through D-Modem
```

## Documentation

- [docs/actsd.md](docs/actsd.md): the server, with app_dmodem and FreePBX
- [docs/acts.md](docs/acts.md): the client
- [docs/protocol.md](docs/protocol.md): the ACTS time code
- [docs/building.md](docs/building.md): the build, the install and the tests
- [docs/STYLE.md](docs/STYLE.md): the rules for the documentation (Simplified Technical English)

## The D-Modem suite

| Repository | What it is |
| --- | --- |
| [D-Modem](https://github.com/D-Modem/D-Modem) | The open V.92 softmodem: dmodemd, libdmodem and the Asterisk, FreeSWITCH and ARI modules |
| [app](https://github.com/D-Modem/app) | The D-Modem app for Android and iOS: a dial-up modem on a SIP call |
| [gui](https://github.com/D-Modem/gui) | The D-Modem desktop app for Windows, macOS, Linux and Haiku, with the modem built in |
| [hardware](https://github.com/D-Modem/hardware) | pico-serial: RP2040 serial adapters and phone-line USB sticks |
| [login](https://github.com/D-Modem/login) | dmodem-login: the login, menu and LDAP provider for dial-up callers |
| [bbs](https://github.com/D-Modem/bbs) | A bulletin board for telnet, SSH, TN3270, TN5250 and modem callers |
| [pbx](https://github.com/D-Modem/pbx) | D-PBX: a telephone system for modems, fax, dial-up providers and bulletin boards |
| [brand](https://github.com/D-Modem/brand) | Logos, colours, type, the naming guide and the shared website theme |

## Licence

The code is under the GNU Affero General Public License, version 3 only.
Refer to [LICENSE](LICENSE). The files in [docs/nist](docs/nist) are
from NIST. Refer to [NOTICE.md](NOTICE.md).
