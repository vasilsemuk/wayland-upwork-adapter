# Architecture

Wayup is a Linux CLI/supervisor, not an upstream Upwork extension. The supported
integration uses a separate, reviewed local application copy. It cannot attach
to an already-running unmodified Upwork process.

```mermaid
flowchart LR
    User[User grants monitor permission] --> Portal[ScreenCast Portal]
    Portal --> PW[Restricted PipeWire remote]
    PW --> Capture[One-shot GStreamer capture]
    Capture --> Go[Go validation and JPEG conversion]
    Go --> IPC[Private Unix frame socket]
    IPC --> Helper[Local Go helper]
    Helper --> Copy[Reviewed screenshot branch in Upwork copy]
    Launch[wayup upwork launch] --> Supervisor[Go supervisor]
    Supervisor --> Copy
```

## Components

- `cmd/wayup` and `internal/cli`: Cobra groups, TOML, compatibility checks and signals.
- `internal/portal`: godbus ScreenCast negotiation and retained authorization.
  Each request opens a new restricted PipeWire remote and reads one frame through
  GStreamer. No continuously cached image is used.
- `internal/frameipc` and `internal/snapshot`: bounded requests, UID checks,
  PNG validation, freshness bounds and JPEG conversion.
- `internal/labrun`: supervision, private session metadata, one-shot launch
  control socket, browser callback dispatch and process-group cleanup.
- `internal/desktop`: host OpenURI integration and recoverable temporary user
  `upwork://` registration.
- `internal/hyprland`: layout-change invalidation. It uses event names and discards
  event payloads; it does not retain titles or collect keyboard/mouse activity.
- `tools/upwork-lab`: exact-build profiles, source verification, screenshot-only
  copy preparation and bubblewrap launch scripts. The historical directory name
  remains to preserve existing callback paths.

## Lifecycle

1. `wayup check` reads dependencies, capabilities and fingerprints without capture.
2. Preparation creates a private application copy/profile; existing data is not
   replaced. The original source and sandbox remain subject to verification.
3. `wayup adapter start` obtains explicit consent, validates an initial local
   JPEG, publishes owner-only metadata/control sockets and waits.
4. `wayup upwork launch` requests launch. The supervisor rechecks capture, build
   identity and other instances before creating the child.
5. The reviewed Wayland branch requests a JPEG through the local helper only
   when Upwork itself requests capture. Upwork's own caller/network behavior is
   otherwise its responsibility; no tracker is started by wayup.
6. Quit/cancellation tears down children, authorization and IPC and restores the
   temporary browser handler. Abnormal termination can require manual recovery.

Portal closure or layout invalidation also emits a metadata-only
`capture-unavailable` line after the initial socket path on the capture child's
stdout. The supervisor consumes this event continuously. Before launch it
refuses further startup; while Upwork is running it reports the failure and
waits for a safe application exit. Capture-child exit also reports unavailable.
It does not operate Upwork's timer or force-close the application on capture
failure. The invalidated Portal lease closes and subsequent IPC requests fail;
recovery requires a restart and explicit authorization.

Managed children use Linux `Pdeathsig=SIGTERM`. Their creating Go goroutines
remain locked to an OS thread until `Wait` completes, since Linux associates
the signal with that thread's lifetime. This lets the capture command cancel
in-flight work and close authorization if its supervisor dies. Abrupt
termination cannot run the supervisor's MIME/metadata cleanup; recovery records
and profiles are retained for conservative manual recovery.

The combined `wayup upwork run` mode follows the same capture/supervision path
without waiting for a second launch command.

## Contracts and boundaries

Image/control endpoints are Unix sockets under a private runtime directory.
Permissions and peer UID checks restrict other users; software running as the
same user is not an independent security boundary. The screenshot response
contains JPEG bytes, dimensions, a filename and operation-bound metadata.

Source-buffer PTS is unavailable. Operation-age checks and a new connection do
not prove absolute source freshness. Invalid, stale-operation, black or
transparent captures are rejected without a cached fallback.

The copy's screenshot expression is changed only for allowlisted archive/binary
fingerprints. Archive packing preserves unrelated file content and updates its
layout/integrity metadata. Unknown builds fail closed. No signed application,
tracking database or billing record is rewritten by the adapter.

Bubblewrap isolates writable profile/tmp state and makes the app/root mounts
read-only, while retaining the upstream sandbox. The application deliberately
uses the host desktop bus and network. This is profile isolation, not a complete
confinement boundary against a compromised application.

See [privacy](privacy.md), [compatibility](compatibility.md) and the
[technical-debt backlog](technical-debt.md) for limitations and remaining work.
