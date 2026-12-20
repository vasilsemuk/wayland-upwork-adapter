# Third-party notices

The project's MIT license covers original adapter code. It does not relicense
Upwork, third-party packages, application assets or system services. This project
is independent of Upwork and does not distribute its original or modified app.
Build fingerprints and minimal matching expressions identify interoperability
points; application code inspected by optional tests stays in the user's own
installation and is not bundled as a test asset.

## Go modules

Versions are pinned in `go.mod`/`go.sum`. The corresponding upstream license texts
are included in `LICENSES/` and should accompany distributed adapter binaries.

| Module | Version | License text |
| --- | --- | --- |
| github.com/godbus/dbus/v5 | v5.2.4 | [BSD-2-Clause](LICENSES/godbus.txt) |
| github.com/pelletier/go-toml/v2 | v2.4.3 | [MIT](LICENSES/go-toml.txt) |
| github.com/spf13/cobra | v1.10.2 | [Apache-2.0](LICENSES/cobra.txt) |
| github.com/spf13/pflag | v1.0.9 | [BSD-3-Clause](LICENSES/pflag.txt) |
| golang.org/x/sys | v0.29.0 | [BSD-3-Clause](LICENSES/x-sys.txt) |
| github.com/inconshreveable/mousetrap | v1.1.0 | [Apache-2.0](LICENSES/mousetrap.txt) |

Mousetrap is an indirect cross-platform Cobra dependency; the supported runtime
here is Linux. Keep this table/license bundle in sync when changing dependencies.

PipeWire, GStreamer/plugins, portal implementations, bubblewrap, Node and the
other system tools retain their own distribution licenses. They are runtime
requirements, not copied into this source repository. Use their upstream or
system-package notices when distributing those tools separately.
