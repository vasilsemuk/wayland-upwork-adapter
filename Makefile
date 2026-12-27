PREFIX ?= /usr/local
BINDIR ?= $(PREFIX)/bin
LIBDIR ?= $(PREFIX)/lib/wayup/upwork-lab
CONNECTED ?= $(CURDIR)/.upwork-connected
DOCDIR ?= $(PREFIX)/share/doc/wayland-upwork-adapter
LICENSEDIR ?= $(PREFIX)/share/licenses/wayland-upwork-adapter
PUBLIC_DOCS := docs/architecture.md docs/compatibility.md docs/manual-validation.md docs/privacy.md docs/publication.md docs/technical-debt.md docs/troubleshooting.md

.PHONY: all test check install prepare-upwork upwork upwork-login adapter launch-upwork doctor public-check
all:
	go build -trimpath -o wayup ./cmd/wayup
	go build -trimpath -o wayup-frame-helper ./cmd/ipc-experiment-helper

test:
	node --test tools/upwork-lab/patch.test.js
	go test ./...

public-check:
	node tools/check-public.js
	node --test tools/check-public.test.js

check:
	node --test tools/upwork-lab/patch.test.js
	go test -race ./...
	go vet ./...

install: all
	install -Dm755 wayup "$(DESTDIR)$(BINDIR)/wayup"
	install -Dm755 wayup-frame-helper "$(DESTDIR)$(BINDIR)/wayup-frame-helper"
	install -Dm755 tools/wayup-upwork "$(DESTDIR)$(BINDIR)/wayup-upwork"
	install -dm755 "$(DESTDIR)$(LIBDIR)"
	install -m644 tools/upwork-lab/prepare.js tools/upwork-lab/profiles.js tools/upwork-lab/verify.js tools/upwork-lab/upwork-windows.lua "$(DESTDIR)$(LIBDIR)/"
	install -m755 tools/upwork-lab/run-connected.sh tools/upwork-lab/return-to-upwork.sh tools/upwork-lab/xdg-open "$(DESTDIR)$(LIBDIR)/"
	# Install only curated docs; ignored local reports stay private.
	install -Dm644 LICENSE "$(DESTDIR)$(LICENSEDIR)/LICENSE"
	install -dm755 "$(DESTDIR)$(DOCDIR)/docs" "$(DESTDIR)$(DOCDIR)/LICENSES"
	install -m644 README.md CONTRIBUTING.md SECURITY.md THIRD_PARTY_NOTICES.md "$(DESTDIR)$(DOCDIR)/"
	install -m644 $(PUBLIC_DOCS) "$(DESTDIR)$(DOCDIR)/docs/"
	install -m644 LICENSES/*.txt "$(DESTDIR)$(DOCDIR)/LICENSES/"

# Verify before every launch. Never replace an existing profile or source ASAR.
prepare-upwork:
	@if [ -e "$(CONNECTED)/active-desktop.json" ] || [ -L "$(CONNECTED)/active-desktop.json" ]; then echo 'Adapter session record exists: use make launch-upwork for a waiting adapter, or quit/recover it before preparing.' >&2; exit 1; fi
	@if [ ! -e "$(CONNECTED)" ]; then node tools/upwork-lab/prepare.js /opt/Upwork "$(CONNECTED)" --connected; fi
	node tools/upwork-lab/verify.js "$(CONNECTED)"
	go build -trimpath -o "$(CONNECTED)/wayup" ./cmd/wayup
	go build -trimpath -o "$(CONNECTED)/helper" ./cmd/ipc-experiment-helper
	install -m700 tools/upwork-lab/return-to-upwork.sh "$(CONNECTED)/return-to-upwork"

upwork: prepare-upwork
	"$(CONNECTED)/wayup" upwork run --login-handler=false --tools-dir "$(CURDIR)/tools/upwork-lab" "$(CONNECTED)"

# Temporary user upwork:// handler; restored when the launcher exits normally.
upwork-login: prepare-upwork
	"$(CONNECTED)/wayup" upwork run --login-handler --tools-dir "$(CURDIR)/tools/upwork-lab" "$(CONNECTED)"

# Two-step workflow: start capture first, then launch its copy from another terminal.
adapter: prepare-upwork
	"$(CONNECTED)/wayup" adapter start --tools-dir "$(CURDIR)/tools/upwork-lab" "$(CONNECTED)"

# Do not prepare/rebuild executables while the adapter owns them.
launch-upwork:
	"$(CONNECTED)/wayup" upwork launch "$(CONNECTED)"

# Read-only environment/build preflight, separate from the developer test suite.
doctor: all
	./wayup check --copy "$(CONNECTED)" --tools-dir "$(CURDIR)/tools/upwork-lab"
