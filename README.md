# wayland-upwork-adapter · wayup

A screenshot adapter for **Arch Linux, Hyprland, Wayland and NVIDIA**, written primarily in Go. It captures the selected monitor through the ScreenCast Portal and PipeWire, then supplies a genuine JPEG to a fingerprint-checked local copy of Upwork Desktop.

The intended workflow is now two steps: **start the adapter, then launch Upwork through the adapter**. The system Upwork installation is left unchanged. Its regular application-menu icon does not use this integration; use the launch command below.

This is an experimental, unofficial integration. A user has confirmed login and a screenshot in the 5.8.0.35 copy. The new two-step workflow has automated fixture coverage, but has not yet been tested with the full graphical application. Work Diary acceptance, actual activity measurements and payment protection are not certified. Upwork still documents [Wayland screenshots as unsupported](https://support.upwork.com/hc/en-us/articles/211064108-How-to-troubleshoot-our-desktop-app-Linux).

## Supported builds

| Upwork build | Electron | Evidence |
| --- | --- | --- |
| **5.8.0.35** | 18.3.15 | The existing screenshot patch is unchanged. Earlier login and an in-app screenshot were confirmed by the user. Work Diary remains unverified. |
| **5.8.0.41** | 36.3.2 | Experimental profile. Official package, archive patch and extracted screenshot-method contract tested offline. Full application, login and real capture inside this build are unverified. |
| Other builds | — | Rejected until their code and fingerprints are reviewed. A matching version number alone is insufficient. |

Profiles are defined in [`tools/upwork-lab/profiles.js`](tools/upwork-lab/profiles.js). The adapter does not download, update or downgrade Upwork automatically. Keep your currently working build while validating an update in a separate copy. See [version compatibility](docs/version-compatibility.md) for the earlier investigation.

## First-time setup

Run the following steps from a terminal inside your Hyprland session, as your normal user. Keep the tracker stopped throughout setup and local tests.

### 1. Open the project directory

Use the location where you downloaded or cloned this project. For the existing checkout on this machine:

```sh
cd /home/vasyl/projects/wayland-upwork-adapter
```

On another machine, replace that path with your checkout directory. Run all `make` commands below from this directory.

### 2. Check the official Upwork installation

The supported upstream installation must be available at `/opt/Upwork`:

```sh
ls /opt/Upwork/upwork /opt/Upwork/uta_native.node /opt/Upwork/resources/app.asar
```

The setup command later checks their actual fingerprints and the original Chrome sandbox. Merely having files with these names is insufficient. Repackaged applications using another Electron or modified ASAR may not match the reviewed builds. Stop at a fingerprint or sandbox error; do not disable those checks.

### 3. Install missing Arch dependencies

Skip packages you already have. System package installation requires normal administrator access; **running the adapter does not require sudo or root**.

```sh
sudo pacman -S --needed go make nodejs bubblewrap dbus xdg-utils \
  pipewire wireplumber xdg-desktop-portal xdg-desktop-portal-hyprland \
  xdg-desktop-portal-gtk gstreamer gst-plugin-pipewire \
  gst-plugins-good gst-plugins-base-libs
```

Use your existing working Hyprland/portal configuration. These instructions do not replace compositor, NVIDIA, monitor or Fontconfig settings. Go 1.21+ is a build dependency; Node is required for copy verification and preparation. The running adapter uses GStreamer and its PipeWire plugin; Python and grim are not required.

### 4. Build and check the environment

```sh
make all
./wayup diagnose
```

Expected results:

- The session reports Wayland and Hyprland.
- `node`, `bwrap`, `gst-launch-1.0`, `gst-inspect-1.0`, `hyprctl` and `xdg-mime` are found.
- GStreamer `pipewiresrc`, `videoconvert`, `pngenc` and `fdsink` report `available=true`.
- A session D-Bus connection is available. `desktop portal present: false` can mean the service has not yet been activated; an actual capture must still pass.

`diagnose` does not take a screenshot or launch Upwork. If a dependency is missing, fix it before continuing. For a development checkout, also run `make check` to execute race tests and `go vet`.

### 5. Prepare the separate copy

Stop the timer and close **all** Upwork instances using **Quit** in the tray. Closing a window may leave Upwork running.

```sh
make prepare-upwork
```

Expected result: `verified experimental copy and original ... fingerprints`, including the detected build and its validation status.

By default, the copy is stored in `.upwork-connected` with its own persistent profile at `.upwork-connected/profile`. An existing profile is preserved. Preparation verifies before rebuilding helpers and does not launch Upwork or request screen access. Do not prepare/rebuild a copy while its adapter is running.

## Daily use: start the adapter, then Upwork

### 6. Start the adapter in terminal A

From the project directory:

```sh
make adapter
```

The command verifies the copy and starts capture. Upwork itself is **not** launched yet.

### 7. Approve screen sharing

In the visible system ScreenCast dialog, select **one monitor** and grant access. Do not dismiss the dialog if you want to proceed. The selection timeout is two minutes by default.

Keep terminal A open and wait for this exact state:

```text
adapter ready; waiting for Upwork launch
```

A local JPEG has been validated, the private launch socket is listening, and the adapter is now waiting. A single Portal permission session is retained; subsequent frame requests do not intentionally open another selection dialog. If permission is denied or setup fails, Upwork will not be launched.

### 8. Launch Upwork from terminal B

Open a second terminal, enter the **same project directory**, and run:

```sh
make launch-upwork
```

Expected result: terminal B reports that the adapter started the Upwork process, and the prepared Upwork window opens. The request returns after process creation; it does not certify that the UI, login, screenshot upload or Work Diary is ready. Read terminal A if the window fails to appear.

Before starting the process, the adapter rechecks the copy, other Upwork instances and capture. It refuses to launch if the stream has become unavailable. No timer is started by wayup.

**Use this command instead of the system Upwork icon, `/opt/Upwork/upwork`, or the copy's executable directly.** Those entry points do not establish this managed capture lifecycle. If another Upwork appears while the adapter is waiting, quit it normally and restart the two-step workflow.

### 9. Sign in if needed

Click **Log in to Upwork** in the prepared application. Your normal browser should open through the host desktop portal. Complete login and allow the external return link to **Upwork via wayup (active copy)** when prompted.

The adapter temporarily selects a user-level `upwork://` handler for this copy and restores the previous setting on exit. The original system application must remain closed. The separate profile keeps its login across normal restarts.

The adapter applies a runtime-only Hyprland floating rule for Upwork windows, keeping their requested sizes. It does not edit your Hyprland configuration. If the tested Lua API is unavailable, a warning is printed and compositor defaults apply.

### 10. Verify locally before relying on tracking

The initial `capture and IPC ready` and later `JPEG ready for local client` messages prove local frame processing, not server acceptance. To request another local JPEG without starting the tracker, run this from terminal B in the project directory:

```sh
wayup_socket=$(node -p 'JSON.parse(require("fs").readFileSync(".upwork-connected/active-desktop.json", "utf8")).Socket')
./wayup ipc-test "$wayup_socket"
```

The command fully decodes a JPEG and prints dimensions, size and timing metadata. It neither saves the image nor sends it to Upwork. Use the actual pixel dimensions of your selected output when checking results; the example screen in earlier tests was 1920×1080.

There is no confirmed screenshot-test button in Upwork. **Do not use Start as a test button:** it starts ordinary tracking. Actual in-app screenshots, Work Diary and real keyboard/mouse activity require the separately agreed, nonbillable procedure in [manual validation](docs/manual-validation.md). Wayup does not collect, count, simulate or replace input activity.

### 11. Stop cleanly

Stop any timer in Upwork first, then choose **Quit** in its tray menu. The adapter closes the Portal session, removes runtime IPC files, restores the temporary login handler and stops its child processes. Both terminals can then be closed.

`Ctrl+C` in terminal A also stops the managed components, including when waiting before launch. Do not use it as a substitute for stopping a live tracker and allowing synchronization. A new application session requires starting the adapter and launching Upwork again.

## Other launch options

### One command

The previous combined workflow is preserved:

```sh
make upwork-login
```

It authorizes capture and launches the prepared copy without waiting for terminal B. `make upwork` also launches immediately, but leaves the OS login handler unchanged; browser return then requires manually selecting `.upwork-connected/return-to-upwork`.

### Installed binaries, without compiling each time

Install into your own profile from the project directory:

```sh
make install PREFIX="$HOME/.local"
```

To keep the existing checkout profile, run **both** commands from the project directory:

```sh
# Terminal A:
"$HOME/.local/bin/wayup-upwork" --adapter "$PWD/.upwork-connected"

# Terminal B, after terminal A reports ready:
"$HOME/.local/bin/wayup-upwork" --launch "$PWD/.upwork-connected"
```

Both commands must refer to the same absolute copy directory. `--launch` only contacts the running adapter; it does not prepare a copy or replace its executables. With no mode flag, `wayup-upwork` uses the combined workflow.

If you omit the directory argument, the installed launcher uses `$XDG_DATA_HOME/wayup/upwork`, or `~/.local/share/wayup/upwork`. That creates a **different copy and login profile** from the checkout default. Do not switch directories unintentionally or delete an old profile to fix login.

The local-source Arch package is available through `makepkg -si`. The package contains both binaries and all runtime scripts; installing/building the full Arch package is separate from the staged installation tests performed during development.

### A newer reviewed build

After separately installing a reviewed official update, use a **new copy directory in both commands**:

```sh
# Terminal A:
make adapter CONNECTED="$PWD/.upwork-connected-5.8.0.41"

# Terminal B:
make launch-upwork CONNECTED="$PWD/.upwork-connected-5.8.0.41"
```

These commands do not install version 5.8.0.41; they inspect whatever is currently in `/opt/Upwork`. That build is still experimental and needs full-application validation. The old copy/profile is retained. A source/copy mismatch is an error, not a reason to disable verification or overwrite a profile.

## Configuration

Optional file: `~/.config/wayup/config.toml`, or `wayup --config FILE ...`:

```toml
consent_timeout = "2m"
tools_dir = "/absolute/path/to/wayland-upwork-adapter/tools/upwork-lab"
```

Explicit CLI flags take precedence. For a longer monitor-selection timeout after `make prepare-upwork`, use:

```sh
.upwork-connected/wayup adapter --consent-timeout 3m \
  --tools-dir "$PWD/tools/upwork-lab" "$PWD/.upwork-connected"
```

Then use `make launch-upwork` from another terminal. This changes consent time, not the allowed frame age. The adapter uses your existing `FONTCONFIG_FILE` or `~/.config/upwork/fonts.conf`, read-only; it does not rewrite Fontconfig files.

## Troubleshooting

| Symptom | Action |
| --- | --- |
| No `adapter ready; waiting for Upwork launch` | Read terminal A. Check the selection dialog, consent timeout, dependencies and first capture error. Do not launch system Upwork instead. |
| `adapter is not waiting for launch` | Start `make adapter` and wait for the exact ready message. Use the same copy path. The copy may already be running, or its adapter may have stopped. |
| `adapter refused launch` | The failure details are in terminal A. The copy or capture may have changed, or another Upwork started. Correct that cause and restart the adapter. |
| Browser returns to a different Upwork | Quit all copies normally and restart through the default `make adapter`/`make launch-upwork` workflow. Confirm the active-copy return handler in the browser. |
| `screenshot request refused` | The request failed. Stop tracking and inspect the reason. No previous frame is substituted as a successful screenshot. |
| Portal closed, monitor changed, or Hyprland config reloaded | Restart and authorize capture again. Monitor changes conservatively invalidate the existing lease. |
| `fingerprint mismatch` / source-copy mismatch | Use a reviewed original build and a separate matching copy. Preserve the existing profile and verification checks. |
| Existing `active-desktop.json` after a crash | Inspect whether its process is still alive. Do not delete the descriptor of an active session. Automatic stale-session recovery is not implemented. |
| Fontconfig, `GTK_IS_WIDGET`, NVIDIA `ReadPixels` warnings | These are documented runtime issues; see the [earlier log review](docs/log-review.md). The adapter does not disable sandboxing or GPU security settings to hide them. |

After an interrupted login-handler session, **once its adapter and Upwork have stopped**, restore the previous user setting:

```sh
.upwork-connected/wayup restore-login-handler "$PWD/.upwork-connected"
```

For another copy, use its actual path. Preserve `login-handler.json` until recovery completes. Avoid publishing raw Upwork logs, login URLs or profile contents: primary application output may contain private information.

## Boundaries and verification

- One selected monitor is supplied to Upwork. Simultaneous multi-monitor output, mixed scaling and lock/unlock behavior are not validated end to end. Pixels are not resized or combined.
- Each request opens a new restricted PipeWire connection under retained authorization. No continuously running GStreamer encoder or image cache is used.
- Capture-operation age is checked; the original PipeWire buffer timestamp is unavailable. Absolute source freshness and freeze detection remain open work.
- Image and launch sockets are private, with UID checks and no network listener. Wayup keeps frames in RAM. Upwork itself retains network access and can store/upload screenshots through its ordinary application behavior.
- Original installation, activity collection and billing records are not modified. The local ASAR copy changes only the screenshot expression in a reviewed Wayland branch.

Checks:

```sh
make test     # Go tests; optional installed-build ASAR contract test
make check    # go test -race ./... and go vet ./...
make all      # build both Go binaries
```

Automated tests use private D-Bus/Unix fixtures, local images and stub launchers. They do not start real Upwork, request a real screen, enable tracking or create Work Diary entries. Missing optional test dependencies/builds can produce skips. The two-step tests cover explicit launch, validation failure, cancellation, private socket permissions and process cleanup; a real graphical run is still required.

See the [technical-debt backlog](docs/technical-debt.md) for priorities, evidence and acceptance criteria. Earlier investigation reports are retained as history; some use Ukrainian and describe commands that have since been removed.

## Layout and removal

`internal/portal` handles godbus and PipeWire capture; `internal/frameipc` and `internal/snapshot` validate and convert frames. `internal/labrun` owns processes and the two-step launch socket. `internal/desktop` handles browser integration. `internal/hyprland` watches layout changes. `tools/upwork-lab` contains the reviewed-build profiles, copy patcher and sandbox launcher.

To remove the adapter, first stop tracking, quit Upwork, stop the adapter and restore any interrupted login handler. Runtime IPC is removed on normal exit. **Do not automatically delete the copy profile:** it may contain login credentials or unsynced work.

For a user-local install, remove the three installed binaries (`wayup`, `wayup-frame-helper`, `wayup-upwork`) and `~/.local/lib/wayup/upwork-lab` after stopping them. An Arch package can be removed normally through the package manager; user profiles remain. Only remove a copy directory after checking synchronization and deciding to discard its data. Leave `/opt/Upwork` untouched. The floating-window rule lasts for the compositor session and can be removed by a normal Hyprland configuration/session reload after the adapter has stopped.
