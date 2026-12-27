# wayup — Wayland screenshots for Upwork

A Go adapter for Arch Linux and Hyprland. It captures a genuine monitor frame through ScreenCast Portal/PipeWire and supplies it to a reviewed local copy of Upwork Desktop. The original `/opt/Upwork` installation is preserved; launch the prepared copy through wayup.

## Start here

For everyday use, there are three actions:

```sh
./wayup check              # Check this desktop and the installed Upwork build
./wayup adapter start      # Terminal A: authorize a monitor and leave this running
./wayup upwork launch      # Terminal B: open Upwork using that adapter
```

First-time copy preparation is explained below. The default copy is `.upwork-connected` when running from this checkout, or the user's data directory for a standard installed `wayup`. `--help` shows the built-in default; `check` prints the resolved copy path. Both launch steps must use the same copy.

| Task | Command | What it does |
| --- | --- | --- |
| Check compatibility | `wayup check` | Reports `PASS`, `WARN`, `FAIL` for the desktop, dependencies, portal capabilities and Upwork fingerprints. No capture dialog or tracker is started. |
| Start the adapter | `wayup adapter start [COPY]` | Asks for a monitor, validates capture, then waits for Upwork. |
| Launch Upwork | `wayup upwork launch [COPY]` | Asks the running adapter to start its prepared copy. |
| Start both together | `wayup upwork run [COPY]` | Combined workflow, including temporary browser-return registration. |
| Test a local frame | `wayup check capture SOCKET` | Decodes one JPEG from an authorized adapter without saving or uploading it. |
| Recover browser login | `wayup repair login COPY` | Restores the previous `upwork://` handler after the affected session has stopped. |

`wayup`, `wayup adapter --help` and `wayup upwork --help` show the available actions and examples. Internal IPC/browser commands and legacy names are hidden from the main help.

This remains an unofficial integration. A user confirmed login and an in-app screenshot with 5.8.0.35. Grouped commands and the new two-step supervisor have automated fixture coverage, but their latest full graphical workflow is not yet verified. Local preflight success does not certify Work Diary, real activity counts or payment protection. Upwork's [Linux guide](https://support.upwork.com/hc/en-us/articles/211064108-How-to-troubleshoot-our-desktop-app-Linux) documents Wayland screenshots as unsupported.

## First-time setup from the checkout

### 1. Open the project directory

Clone this repository, then run commands as your normal user inside Hyprland:

```sh
git clone https://github.com/vasilsemuk/wayland-upwork-adapter.git
cd wayland-upwork-adapter
```

If you already have a checkout, open that directory instead. Keep the tracker stopped during setup and local tests.

### 2. Install missing dependencies

A reviewed official Upwork build must already be installed in `/opt/Upwork`. The adapter does not install or update it. Repackaged applications with different binaries may not match the reviewed fingerprints.

Arch runtime dependencies, plus Go 1.21+ and Make for building:

```sh
sudo pacman -S --needed go make nodejs bubblewrap dbus xdg-utils \
  pipewire wireplumber xdg-desktop-portal xdg-desktop-portal-hyprland \
  xdg-desktop-portal-gtk gstreamer gst-plugin-pipewire \
  gst-plugins-good gst-plugins-base-libs
```

Package installation uses normal administrator access. **Run wayup without sudo.** Keep your existing Hyprland, NVIDIA, portal and Fontconfig configuration. Python and grim are not required.

### 3. Build and check compatibility

```sh
make all
./wayup check
```

Read the results:

- **PASS:** this individual preflight check succeeded.
- **WARN:** further setup or manual verification is needed. A missing prepared copy is a warning; prepare it in the next step.
- **FAIL:** fix the reported blocking issue before launching the adapter. Missing dependencies, an unsupported portal or unknown Upwork fingerprints are failures.

Exit status is `0` when there are no blocking preflight issues and nonzero on failure. The command reads configuration/capabilities and hashes; it does not request screen access, open Upwork or change the system installation. D-Bus may activate the desktop portal to query its capabilities. The runtime-validation warning is expected: permission, real pixels and server acceptance require separate checks.

Checkout shortcut: **`make doctor`** builds the binaries and runs this preflight. **`make check` is different:** it runs developer race tests and `go vet`.

### 4. Prepare the separate copy

Stop any timer, then use **Quit** in the tray to close all Upwork instances. Closing a window may leave a process running.

```sh
make prepare-upwork
```

Expected: `verified experimental copy and original ... fingerprints`, with the detected version and evidence level. This creates or verifies `.upwork-connected`, installs its local helpers, and preserves its existing profile. It does not open a capture dialog or Upwork. Do not prepare/rebuild a copy while its adapter is active.

## Daily use

### 5. Start capture in terminal A

From the project directory:

```sh
./wayup adapter start
```

Select **one monitor** in the visible system dialog and grant access. Wait for this exact state, leaving terminal A open:

```text
adapter ready; waiting for Upwork launch
```

The adapter has validated a local JPEG and is waiting. The permission session is retained; a new frame is read on demand. Denial or capture failure prevents application launch. `make adapter` is an alternative that prepares/builds first, then starts the same mode.

### 6. Open Upwork from terminal B

Enter the same project directory in a second terminal:

```sh
./wayup upwork launch
```

The adapter rechecks the copy, other instances and capture, then creates the Upwork process. A process-start acknowledgement does not certify UI readiness, login or screenshot upload; read terminal A if the window fails to appear. No tracker timer is started by wayup.

Use this action for the managed copy. The system Upwork icon and direct executable do not establish this capture lifecycle. If you select a custom `COPY`, pass it to both commands. Checkout shortcut: `make launch-upwork`.

### 7. Sign in and verify safely

Click **Log in to Upwork**, complete login in your normal browser, and allow return to **Upwork via wayup (active copy)**. The default adapter/combined commands temporarily register a user `upwork://` handler and restore it on exit. Keep system Upwork closed. Login persists in the separate copy profile.

A runtime-only Hyprland rule makes Upwork windows float with their requested sizes. Your compositor configuration files are not edited. Unsupported rule APIs produce a warning and use compositor defaults.

For another local frame, without starting tracking, run in terminal B:

```sh
wayup_socket=$(node -p 'JSON.parse(require("fs").readFileSync(".upwork-connected/active-desktop.json", "utf8")).Socket')
./wayup check capture "$wayup_socket"
```

The client reports decoded JPEG dimensions, size and timing; it does not save or upload the image. `JPEG ready for local client` is local evidence only. There is no confirmed screenshot-test button in Upwork: **Start begins ordinary tracking**. Use only a separately agreed [nonbillable validation procedure](docs/manual-validation.md) for Work Diary and real activity. The adapter does not collect or simulate keyboard/mouse events.

### 8. Stop cleanly

Stop tracking in Upwork first, allow synchronization, then choose **Quit** in its tray menu. The adapter stops capture/children, cleans runtime IPC and restores the login handler. `Ctrl+C` in terminal A also shuts down, including before application launch; it is not a substitute for stopping a live tracker safely.

If the Portal closes or Hyprland invalidates the monitor layout, terminal A reports **capture unavailable** immediately, without waiting for another screenshot request. A waiting adapter refuses launch. An already-running Upwork stays open so you can stop tracking, allow synchronization and quit safely; wayup cannot pause its timer for you. Restart the adapter and explicitly authorize the screen again. Capture-service failure follows the same safe-exit procedure. No old image is returned as a fallback.

On Linux, managed children receive a termination signal if their supervisor dies unexpectedly. An interrupted supervisor can still leave session metadata or a login-handler recovery record; follow the recovery instructions below rather than deleting profile data.

A new Upwork session uses the two launch steps again. A combined alternative is `./wayup upwork run`, or `make upwork-login`.

## Installed use

Build and install under your account:

```sh
make install PREFIX="$HOME/.local"
```

For a new installed profile:

```sh
"$HOME/.local/bin/wayup" check
"$HOME/.local/bin/wayup-upwork" --adapter   # Terminal A: prepares the copy if needed
"$HOME/.local/bin/wayup" upwork launch     # Terminal B, after authorization/readiness
```

The standard installation defaults to `$XDG_DATA_HOME/wayup/upwork`, or `~/.local/share/wayup/upwork`. To retain this checkout's existing login, specify its **same absolute copy path** in both steps:

```sh
# Run from the checkout:
"$HOME/.local/bin/wayup-upwork" --adapter "$PWD/.upwork-connected"
# In another terminal, from the checkout:
"$HOME/.local/bin/wayup" upwork launch "$PWD/.upwork-connected"
```

The installed bootstrap `wayup-upwork` handles copy preparation using ready-built helpers, without a Go compiler at runtime. It also retains `--launch` and combined mode for existing scripts. No profile is silently migrated or deleted. `makepkg -si` builds the included local-checkout Arch package; staged installation tests are not a full clean-machine package test.

## Supported builds and updates

| Build | Electron | Evidence |
| --- | --- | --- |
| **5.8.0.35** | 18.3.15 | Unchanged screenshot patch; earlier login and screenshot user-confirmed. Work Diary unverified. |
| **5.8.0.41** | 36.3.2 | Experimental: official archive and extracted-method contract checked offline. Full app, login and real capture inside it unverified. |
| Others | — | Rejected until reviewed; matching version text is insufficient. |

Profiles are in [`tools/upwork-lab/profiles.js`](tools/upwork-lab/profiles.js). After separately installing a reviewed update, use a new copy rather than overwriting a signed-in profile. From this checkout:

```sh
make prepare-upwork CONNECTED="$PWD/.upwork-connected-5.8.0.41"
./wayup adapter start "$PWD/.upwork-connected-5.8.0.41"
# Terminal B:
./wayup upwork launch "$PWD/.upwork-connected-5.8.0.41"
```

The directory name does not install that version: preparation inspects the actual `/opt/Upwork`. Preserve old profiles and unsynced work. See the [earlier version assessment](docs/compatibility.md).

## Configuration and advanced checks

Optional TOML: `~/.config/wayup/config.toml` or `wayup --config FILE ...`:

```toml
copy_dir = "/absolute/path/to/.upwork-connected"
tools_dir = "/absolute/path/to/wayland-upwork-adapter/tools/upwork-lab"
consent_timeout = "2m"
```

An explicit `COPY` overrides `copy_dir`; command flags override their TOML values. Standard installations detect their script directory. A prepared copy's own `wayup` defaults to that copy. Configuration is loaded for start/launch/preflight; internal IPC, browser callbacks and login recovery do not depend on it.

```sh
./wayup check --copy /absolute/copy --tools-dir /absolute/adapter-scripts
./wayup adapter start --consent-timeout 3m /absolute/copy
./wayup upwork launch /absolute/copy
```

The timeout covers monitor selection, not relaxed frame freshness. Fontconfig uses your `FONTCONFIG_FILE` or `~/.config/upwork/fonts.conf`, read-only.

Legacy invocations `adapter COPY`, `upwork COPY`, `launch`, `diagnose`, `ipc-test` and `restore-login-handler` remain callable for existing scripts; new instructions use the grouped names. Use `wayup check capture` only after capture is authorized; it can request real pixels, unlike the default preflight.

## Troubleshooting and recovery

| Problem | Action |
| --- | --- |
| Compatibility `FAIL` | Follow that item's hint and rerun `wayup check`. Do not test by starting paid tracking. |
| Copy not prepared | Run `make prepare-upwork`, or the installed bootstrap `wayup-upwork --adapter`. |
| Adapter not ready | Check the visible permission dialog and terminal A's first capture error. Wait for the exact ready message. |
| Launch refused | Read terminal A: capture/copy may have changed, or another Upwork started. Restart after correcting the cause. |
| Browser opens another Upwork | Quit all copies normally and restart the managed flow; select the active-copy return handler. |
| `screenshot request refused` | Stop tracking and inspect the cause. An old frame is not substituted as success. |
| Portal closed, monitors/config changed | Restart and authorize capture again. |
| Existing session record after a crash | Inspect whether its process still lives. Do not delete a live descriptor. Automatic stale-session recovery is not implemented. |
| Fontconfig/GTK/NVIDIA warnings | See the [earlier log review](docs/troubleshooting.md); sandbox/GPU controls are not disabled to hide warnings. |

After an interrupted session, **once its adapter and Upwork are stopped**, restore browser-return settings:

```sh
./wayup repair login "$PWD/.upwork-connected"
```

Use the actual affected copy path. Keep `login-handler.json` until recovery completes. Avoid sharing raw Upwork logs, login URLs or profile contents without redaction.

## Verification boundaries, development and removal

- One monitor is supplied. Combined monitors, mixed scaling and lock/unlock need end-to-end testing. Actual pixels are not resized or invented.
- No continuous encoder or cached screenshot fallback runs between requests. The original PipeWire buffer timestamp is unavailable; operation-age checks do not prove absolute source freshness.
- Private image/control sockets use UID checks and no network listener. Wayup keeps frames in RAM; Upwork retains its own network/storage behavior.
- The original installation, activity collection and billing records are not modified. Only a reviewed screenshot expression in a local ASAR copy changes.

Developer commands: `make public-check` (publication boundary checks), `make test` (Go tests), `make check` (race + vet), `make all` (build). User compatibility preflight: `./wayup check` or `make doctor`. Fixture tests do not start real Upwork, capture a real screen or create Work Diary entries; optional upstream tests may skip without an installed reviewed build.

See the [technical-debt backlog](docs/technical-debt.md) for remaining work and acceptance criteria. Only the curated public guides are included in Git; local investigation logs and reports are excluded.

To remove wayup: stop tracking, quit Upwork, stop the adapter and restore any interrupted handler first. Installed user-local files are `~/.local/bin/{wayup,wayup-frame-helper,wayup-upwork}` and `~/.local/lib/wayup/upwork-lab`, plus `~/.local/share/doc/wayland-upwork-adapter` and `~/.local/share/licenses/wayland-upwork-adapter`. Remove copy/profile data only after synchronization and an explicit decision to discard it. Leave `/opt/Upwork` untouched. Runtime IPC is removed on normal exit; the floating rule can be cleared by a normal Hyprland reload/session restart after stopping the adapter.


## Contributing, security and license

Read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a change and [SECURITY.md](SECURITY.md) for private vulnerability reporting. The [architecture](docs/architecture.md), [compatibility evidence](docs/compatibility.md), [privacy boundaries](docs/privacy.md), [manual test plan](docs/manual-validation.md) and [technical-debt backlog](docs/technical-debt.md) describe the implementation and its limits.

Original adapter code is available under the [MIT license](LICENSE). Dependencies retain their own licenses; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Upwork is a third-party application/trademark. This project is not affiliated with or endorsed by Upwork and does not distribute its application, modified copies, accounts or assets.

Maintainers: use the [publication checklist](docs/publication.md) before publishing a repository or release. Source preparation and CI do not certify paid tracking.
