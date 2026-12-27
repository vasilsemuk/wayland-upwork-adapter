# Technical debt and delivery plan

Reviewed: **2026-12-20**, against this checkout and its tests. This is a source-based engineering backlog, not a claim that the gaps have been fixed or a certification of tracking/payment behavior. Priorities describe what blocks the goal: **start the adapter, then launch Upwork and trust the screenshot path**.

The working Portal/PipeWire/IPC implementation should be retained. Do not solve this backlog by fabricating activity, replaying screenshots, weakening permissions/sandboxing, changing billing data or automatically deleting user profiles.

## Changes delivered in this iteration

- `wayup adapter COPY` authorizes capture and waits; `wayup launch COPY` requests application launch. The adapter owns the child process and lifetime.
- `make adapter` and `make launch-upwork` expose that workflow from a checkout. Installed equivalents are `wayup-upwork --adapter COPY` and `--launch COPY`. Combined launch remains available.
- The new owner-only launch socket accepts one explicit request. Before launch, the copy, other instances and a new capture are rechecked. Launch-only mode does not rebuild or overwrite executables in use. Preparation and adapter startup also refuse an existing session record before replacing helpers or opening another consent flow.
- Version-suffixed `.upwork-connected-*` directories are now ignored by Git, matching the documented upgrade-copy names and protecting their profiles from accidental source commits.
- README is now an English walkthrough with expected results, consent, login, recovery and verification boundaries.
- Fixture tests cover the added lifecycle and refusal cases. **The complete two-step graphical workflow has not yet been run against real Upwork.**

## CLI usability follow-up

Public commands are grouped under `adapter`, `upwork`, `check` and `repair`. The default `check` now reads desktop capabilities, dependencies and installed/copied build fingerprints, reports PASS/WARN/FAIL, and exits nonzero for blocking issues. It never requests capture. Explicit capture validation lives under `check capture`; internal and legacy commands are hidden but remain callable. `make doctor` is user preflight, while `make check` remains the developer suite.

Root configuration is now scoped: browser callbacks, private IPC and handler recovery ignore unrelated TOML errors. `copy_dir` is shared by start/launch/check, with explicit arguments taking precedence. Standard installed defaults follow the installed wrapper's data/tools layout. These address part of D09; arbitrary layouts, configuration edge cases and full runtime evidence remain open.

The grouped CLI/preflight follow-up passed race tests, vet, the unchanged 5.8.0.35 ASAR contract and staged-install checks. On the current real desktop, preflight reported zero blocking issues and one expected runtime-validation warning; no screen permission dialog, Upwork process or timer was started by that check. Original installation checksums remained unchanged.

## P0 — release and trust blockers

### D01. Full-application evidence and Work Diary acceptance

**Confirmed gap:** local JPEG delivery and a successful child-process launch do not establish the application's actual screenshot consumption, upload or Work Diary result. Earlier 5.8.0.35 screenshots were user-confirmed; the latest orchestration/shared-bus changes and 5.8.0.41 still need full-application validation. Keyboard/mouse tracking across native Wayland applications is an observation to verify, not an adapter guarantee.

**Next work:** run the [manual validation plan](manual-validation.md) first with tracking stopped. Obtain an explicitly agreed nonbillable procedure before checking Work Diary. Keep screenshot, activity and server-acceptance evidence separate.

**Done when:** each claimed build has recorded graphical startup/login/quit results and real screenshot dimensions/content, plus an agreed end-to-end result where available. Unknowns remain clearly labeled. No automated test touches live billing.

Evidence: [build profiles](../tools/upwork-lab/profiles.js), [method contract test](../tools/upwork-lab/test-patch.js), [runner](../internal/labrun/connected.go).

### D02. Upstream integration and support status

**Confirmed gap:** integration replaces one screenshot expression in a local ASAR copy. No supported upstream screenshot-provider extension has been established. Upwork's [Linux guide](https://support.upwork.com/hc/en-us/articles/211064108-How-to-troubleshoot-our-desktop-app-Linux) still says Wayland screenshots are unsupported. Technical success does not establish policy compliance or payment protection.

**Next work:** ask Upwork for an approved integration/provider mechanism or native Wayland support. Confirm the acceptability and limits of the local-copy approach before relying on it for paid work. Keep exact-build checks until a supported contract replaces this dependency.

**Done when:** documented upstream guidance exists, or the product explicitly remains an unofficial experiment without a payment-protection claim. This is partly an external dependency, not a task that can be fixed solely in Go.

### D03. Source freshness and screen-lock behavior

**Confirmed gap:** the IPC reports capture-operation bounds, not compositor/PipeWire PTS. A new connection avoids the old local image cache, but does not prove that the source buffer is new. Lock/unlock has no dedicated state handler in the adapter; current layout watching only handles monitor/config events.

**Next work:** investigate obtaining trusted buffer timestamps/sequence data from a native PipeWire or GStreamer appsink binding; preserve explicit consent. Test actual compositor behavior on lock/revocation. Reject unavailable/invalid capture without replaying earlier frames. Do not use changing pixels as proof of freshness: static screens are valid.

**Done when:** timestamp origin and clock mapping are documented, frozen-source/lock scenarios have runtime evidence, and errors cannot be reported as fresh successful capture. Keep the current limitation explicit until then.

Evidence: [session source](../internal/frameipc/session.go), [ScreenCast lease](../internal/portal/session.go), [layout guard](../internal/hyprland/capture.go).

## P1 — reliable everyday operation

### D04. Application-menu launch experience

**Confirmed gap:** two-step CLI launch now exists, but an ordinary system Upwork icon still opens the unmodified application. There is no installed, clearly labeled application-menu entry for requesting launch from the adapter. Attaching an existing system process is not implemented.

**Next work:** add an opt-in `Upwork via wayup` launcher bound to the selected copy, with visible errors if the adapter is not ready. Preserve the system icon/application and user MIME preferences. Consider a small status/tray surface after the CLI state model is reliable.

**Done when:** users can start the adapter, approve a screen, then open the clearly identified managed Upwork entry without knowing paths. Wrong-copy/missing-adapter errors are visible; clicking twice never creates two primary instances.

Evidence: [installed entry point](../tools/wayup-upwork), [launch client](../internal/labrun/launch.go), [README](../README.md).

### D05. Runtime health and permission-loss state propagation

**Implemented after the code audit:** Portal/layout invalidation now emits an immediate metadata-only event to the supervisor and closes the unusable lease. Waiting startup is refused. A running Upwork is kept alive with an explicit `capture unavailable` message so the user can stop tracking, synchronize and quit safely. Capture-service exit follows the same policy. IPC never supplies a fallback image. Regression tests cover notification without a screenshot request, refusal before launch and preserving a running application on capture failure.

**Remaining work:** graphical validation of revocation/layout changes and a desktop/tray status surface. Recovery currently requires safe quit, restart and explicit consent; there is no automatic replacement session or timer control.

**Done when:** revocation/stream/layout failures are visible immediately, launch is blocked while unavailable, and recovery cannot return an old frame. Validate both mocks and real backend behavior.

Evidence: [IPC command](../internal/cli/frameipc.go), [connected runner](../internal/labrun/connected.go), [Portal lease](../internal/portal/session.go).

### D06. Crash recovery and stale session ownership

**Implemented after the code audit:** managed children receive Linux parent-death SIGTERM, with the creating OS thread retained until `Wait` finishes. A regression test kills a fixture supervisor and verifies its child stops. MIME restoration also handles default-handler lists, removes its entry from any position and preserves a concurrently chosen primary/fallbacks.

**Confirmed remaining gap:** `active-desktop.json` is created exclusively; a stale file can block the next session. Callback reads check PID start time, but startup does not automatically recover a proven-dead descriptor. SIGKILL can leave the temporary URI-handler recovery record and runtime directories.

**Next work:** add a per-user/copy ownership lock and a conservative recovery command. Prove process death/identity and ownership before cleaning only adapter-owned artifacts. Restore the URI handler without overwriting concurrent user changes. Never remove profile data as recovery.

**Done when:** crash/reboot/stale-PID tests and a manual kill/restart test recover predictably, with active sessions protected. Keep exact prior MIME restoration tests.

Evidence: [session metadata](../internal/labrun/callback.go), [URI handler](../internal/desktop/handler.go), [child lifecycle](../internal/labrun/run.go).

### D07. Cross-copy instance races and update coordination

**Confirmed gap:** `/proc` checks are a point-in-time scan and metadata exclusivity is per copy. Two adapters using different copy directories, or a separately launched system Upwork between check and process creation, are not protected by a global launch lock. Verification also intentionally rejects a copy after its system source changes.

**Next work:** serialize managed launches per user and recheck instances at the final launch boundary. Keep updates separate from active capture/tracking. Establish a reviewed copy-upgrade and profile-migration policy; source, helper, app and sandbox must not be mixed across builds.

**Done when:** concurrent-start/update tests either select one owner or refuse clearly. No existing Upwork is terminated automatically and no signed-in/unsynced profile is overwritten.

Evidence: [instance scan](../internal/labrun/instances.go), [runner](../internal/labrun/connected.go), [verifier](../tools/upwork-lab/verify.js).

### D08. Real multi-monitor and scaling contract

**Confirmed gap:** lower-level Portal code can describe several streams, but the integrated `SessionSource` requires exactly one monitor. There is no verified desktop composition, per-monitor Upwork contract or end-to-end mixed-DPI test.

**Next work:** establish what each supported Upwork build expects, then implement only that supported image contract. Test actual monitors, negative coordinates, rotation, fractional scaling and topology changes. Do not invent missing monitor contents or silently downscale.

**Done when:** image content and physical dimensions match all advertised output configurations in the application and the agreed end-to-end test. Until then, advertise one selected monitor only.

Evidence: [session source](../internal/frameipc/session.go), [capture metadata](../internal/portal/screencast.go).

### D09. Configuration scope and consistent copy selection

**Confirmed gap:** the earlier global TOML loading has been corrected for browser callbacks, IPC and recovery. Start/launch/preflight still read TOML, and Make overrides/direct CLI flags must remain consistent. Nonstandard install paths and config-edge-case coverage need further work.

**Next work:** scope config loading to commands that need it; make recovery independent. Define one documented copy/source/tools selection policy with CLI precedence. Validate values before requesting screen access. Do not auto-migrate existing profiles when defaults change.

**Done when:** recovery/callback/launch work with unrelated malformed config, custom-config launches pass their intended values to children, and the same configured copy is used by both steps.

Evidence: [CLI root](../internal/cli/root.go), [capture child arguments](../internal/labrun/capture.go), [installed launcher](../tools/wayup-upwork).

## P2 — reproducibility, efficiency and maintainability

### D10. Reproducible build-profile tests and CI

**Implemented after the code audit:** `make test`/`make check` (and therefore CI) always execute standalone Node tests for ASAR repacking, integrity, bounds, ambiguous branches, fingerprint refusal and screenshot IPC success/errors. Synthetic archives/profile data are confined to an isolated test VM executing the unmodified production patcher. No production fingerprint bypass, proprietary fixture or real Upwork launch is added.

**Remaining work:** the separate Go real-ASAR contract test still depends on an installed reviewed Upwork and can skip without it. The 5.8.0.41 archive was tested from a temporary upstream download, not through an automated upstream-package matrix. Add documented, checksum-verified optional package jobs while respecting redistribution/license terms. The declared minimum Go version is not covered by the current CI matrix.

**Done when:** core failure behavior is tested independently of a developer's installation, each advertised profile has reproducible contract evidence, and skipped upstream tests are visible rather than treated as runtime certification.

Evidence: [mandatory synthetic tests](../tools/upwork-lab/patch.test.js), [optional Go ASAR test](../internal/frameipc/lab_copy_test.go), [real-archive patch tests](../tools/upwork-lab/test-patch.js), [patcher](../tools/upwork-lab/prepare.js).

### D11. Long-duration resource measurements and frame pipeline cost

**Confirmed gap:** earlier short idle samples are not a benchmark of current full-app usage. Capture currently starts a GStreamer process and encodes PNG, then Go validates/decodes and JPEG-encodes it; JSON adds base64 copies. The redundant IPC PNG decode was removed, but peak memory/CPU at 4K/large displays is not measured.

**Next work:** measure idle CPU, RSS/PSS, peak capture memory/latency, file descriptors and process count over long runs, repeated frames and permission cycles. Separate Go, Upwork, portal/compositor and shared-memory costs. Only then evaluate direct buffer/JPEG delivery or a reusable native pipeline without reviving stale-frame caching.

**Done when:** a reproducible report covers the supported NVIDIA/display configurations, no encoder remains idle unnecessarily, resources do not grow across repeated cycles, and optimizations preserve genuine frames and validation.

Evidence: [GStreamer pipeline](../internal/portal/screencast.go), [JPEG conversion](../internal/snapshot/snapshot.go), [IPC serialization](../internal/frameipc/server.go).

### D12. Packaging and source-path assumptions

**Confirmed gap:** `PKGBUILD` uses the local checkout (`source=()`/`$startdir`), not a release source archive. Preparation accepts a source path, while verification fixes `/opt/Upwork`. The installed shell entry point assumes the standard bin/relative-lib layout. Helpers/tools are spread across Go, Node, Bash and Lua, with legacy `lab` names.

**Next work:** publish a reproducible source package/checksums and test an actual clean package build/install. Choose and enforce supported source/install layouts; keep build/runtime dependencies explicit. Rename internals only when it reduces confusion, preserving active descriptor/callback paths and user data.

**Done when:** clean-machine installation follows README without a compiler at runtime, all required scripts/profiles ship, and supported path/layout choices are tested. Do not broaden compatibility claims to repackaged Upwork without evidence.

Evidence: [PKGBUILD](../PKGBUILD), [Makefile](../Makefile), [installed launcher](../tools/wayup-upwork), [verifier](../tools/upwork-lab/verify.js).

### D13. Protocol boundaries, status and log export

**Confirmed gap:** screenshot IPC has strict bounded JSON, while launch control is a small one-shot line protocol. Neither has a version handshake or structured capability/status query. CLI logs show state, but no supported redacted diagnostic bundle exists; primary Upwork output is forwarded to the terminal.

**Next work:** document wire contracts, size/timeout limits and error categories; add version negotiation only as needed for independently updated components. Centralize private-socket validation to avoid diverging screenshot/control rules. Provide metadata-only status and deliberate, redacted log export; never include JPEGs, login URIs or profile contents by default.

**Done when:** mixed helper/adapter versions refuse clearly, status cannot claim Work Diary success, malformed requests remain bounded, and exported diagnostics have tested privacy boundaries.

Evidence: [frame client/server](../internal/frameipc/client.go), [launch protocol](../internal/labrun/launch.go), [browser callback](../internal/labrun/callback.go).

### D14. Fontconfig/GTK/NVIDIA runtime warnings and isolation scope

**Confirmed gap:** the existing Fontconfig workaround is preserved, but the precise parser/library source of the earlier warnings was not isolated. GTK/NVIDIA warnings remain upstream/runtime findings. The copy sandbox deliberately shares the host desktop bus and network; it is profile isolation, not a complete security boundary against a compromised application.

**Next work:** reproduce warnings per reviewed runtime and record actual library/environment differences. Document the threat model and permissions; evaluate narrower desktop-bus access only with interoperability tests. Keep the current sandbox and user Fontconfig intact; do not hide errors or disable GPU/sandbox controls merely to produce clean logs.

**Done when:** reproduced issues have attributed causes and tested fixes, or remain honest upstream limitations. Runtime/browser/capture tests prove that any isolation change still works with explicit permission.

Evidence: [sandbox launcher](../tools/upwork-lab/run-connected.sh), [public troubleshooting guide](troubleshooting.md).

## Suggested order

1. Run the new two-step graphical workflow with tracking stopped; record 5.8.0.35 results and resolve startup/login regressions first (D01).
2. Agree the upstream/nonbillable validation boundary (D01–D02). Do not label the tool ready for paid tracking based on local frames alone.
3. Fix recovery/config/health propagation (D05–D07, D09), then add the clearly labeled application-menu launcher (D04).
4. Establish real freshness/lock and monitor evidence (D03, D08). Validate 5.8.0.41 in a separately installed/copy environment.
5. Add reproducible CI/packages and measured optimization (D10–D14).

All items above are open unless explicitly listed as delivered. This review did not start a paid timer, modify Work Diary, change input collection or run a real graphical session automatically.

## Checks completed for this review

`make check` (race tests and vet), both Go builds, the installed 5.8.0.35 ASAR contract, shell syntax and a staged `make install` passed. The staged verifier successfully loaded its build profiles and checked the current copy. README/manual/backlog local links were checked. All 78 regular files in `/opt/Upwork` matched the pre-change checksum manifest. No live graphical Upwork, new screen-sharing request, paid tracking or Work Diary operation was performed.
