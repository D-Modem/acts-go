# acts-go: an ACTS time server (actsd) and client (acts) for D-Modem (Go 1.22 or later)
#
#   make                 build actsd and acts
#   make actsd           build the server alone
#   make acts            build the client alone
#   make test            go vet and the tests
#   make install         install the programs into $(BINDIR), the samples into
#                        $(CONF_DIR) and the systemd unit into $(SYSTEMD_UNIT_DIR).
#                        Files that are already there are kept.
#   make install actsd   install only the named programs (and their files)
#   make clean           remove the programs

GO ?= go
BINDIR ?= /usr/local/bin
CONF_DIR ?= /etc/acts
SYSTEMD_UNIT_DIR ?= /etc/systemd/system
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

PROGRAMS := actsd acts
# "make install actsd" installs actsd alone; "make install" installs all.
SELECTED := $(filter $(PROGRAMS),$(MAKECMDGOALS))
INSTALL_PROGRAMS := $(if $(SELECTED),$(SELECTED),$(PROGRAMS))

all: $(PROGRAMS)

# -buildvcs=false: git refuses a checkout that belongs to a different user
# (sudo make in your clone), and that stops the build.
actsd acts: FORCE
	$(GO) build -buildvcs=false -ldflags "$(LDFLAGS)" -o $@ ./cmd/$@

test:
	$(GO) vet ./...
	$(GO) test ./...

install: $(INSTALL_PROGRAMS)
	set -e; for p in $(INSTALL_PROGRAMS); do \
		install -D -m 755 $$p $(DESTDIR)$(BINDIR)/$$p; \
	done
	set -e; if echo " $(INSTALL_PROGRAMS) " | grep -q ' actsd '; then \
		[ -e $(DESTDIR)$(CONF_DIR)/actsd.conf ] || \
			install -D -m 644 samples/actsd.conf.sample $(DESTDIR)$(CONF_DIR)/actsd.conf; \
		if [ ! -e $(DESTDIR)$(SYSTEMD_UNIT_DIR)/actsd.service ]; then \
			sed -e 's|/usr/local/bin/|$(BINDIR)/|g' -e 's|/etc/acts/|$(CONF_DIR)/|g' \
				samples/actsd.service.sample > actsd.service.tmp; \
			install -D -m 644 actsd.service.tmp $(DESTDIR)$(SYSTEMD_UNIT_DIR)/actsd.service; \
			rm -f actsd.service.tmp; \
		fi; \
	fi
	set -e; if echo " $(INSTALL_PROGRAMS) " | grep -q ' acts '; then \
		[ -e $(DESTDIR)$(CONF_DIR)/acts.conf ] || \
			install -D -m 644 samples/acts.conf.sample $(DESTDIR)$(CONF_DIR)/acts.conf; \
	fi

clean:
	rm -f $(PROGRAMS) actsd.service.tmp

.PHONY: all test install clean FORCE
