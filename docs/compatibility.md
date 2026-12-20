# Compatibility and evidence

This table describes reviewed upstream Linux x86_64 builds, not a version range
or a promise about every future Upwork update.

| Upwork | Bundled Electron | Evidence level |
| --- | --- | --- |
| 5.8.0.35 | 18.3.15 | Exact-copy patch preserved. Earlier login and an in-app screenshot were user-confirmed. Latest full graphical orchestration and Work Diary need validation. |
| 5.8.0.41 | 36.3.2 | Official package, archive layout and extracted screenshot-method contract tested offline. Full app, login and real capture inside this build are unverified. |
| Other builds | — | Rejected until reviewed and added to the allowlist. |

`tools/upwork-lab/profiles.js` is the authoritative fingerprint registry.
`wayup check` verifies the installed source at `/opt/Upwork`, the upstream sandbox
ownership/mode and any selected prepared copy. It queries ScreenCast capabilities
without creating a capture session. A successful preflight is not a frame,
application, activity or Work Diary acceptance test.

## Capture integration

The reviewed application method `out/main/main.js:collectUserActivity(L,R)` has a
Wayland branch returning an empty `screenSnap` before native/Electron capture.
The local-copy patch changes only that screenshot expression to request the
existing Go IPC helper. Native activity collection and its output are untouched.
There is no established upstream-supported external screenshot-provider API.

5.8.0.35 stores `main.js` last in its packed archive; 5.8.0.41 has files after it.
The repacker adjusts subsequent offsets, retains every other file's bytes and
metadata, and checks a pinned output hash. Offline tests validate the method's
result/failure contract. Test JPEG markers are explicitly local fixtures; they
are never supplied to a live Upwork session.

| Build | SHA-256 of reviewed patched archive |
| --- | --- |
| 5.8.0.35 | `2b467aa2af01934b43de40c6564036b2733eccf04e8e4d6f8320b282123c377a` |
| 5.8.0.41 | `b286c6b564b0525c10bc17f4e5bd3bb6eed22b0e0a7092b1e7bb676b139c1821` |

No upstream archive, executable, modified application or proprietary image asset
is distributed in this repository. Optional tests read a user's own reviewed
installation and skip explicitly when it is unavailable.

## Updates

Do not infer compatibility from version text or a matching substring. Inspect a
checksum-verified official package outside the system installation, review its
caller/contract and archive layout, and test a new exact-build profile offline.
Do not execute package scripts or relax sandbox/fingerprint checks to run an
unreviewed extracted application.

After a separately installed reviewed update, prepare a new copy directory and
use that same directory for both launch steps. Keep the prior profile and check
synchronization before deciding what data to discard. The adapter does not
perform automatic upgrades, profile migration or downgrades.

Run the [manual validation plan](manual-validation.md) before advertising runtime
support for an additional build. Record local capture, full-app behavior and
Work Diary evidence separately. The [technical-debt backlog](technical-debt.md)
tracks missing PTS, lock/revocation, multi-monitor and upstream integration work.

## Upstream references

- [Official download page](https://www.upwork.com/ab/downloads?os=linux).
- [Official 5.8.0.41 package](https://upwork-usw2-desktopapp.upwork.com/binaries/v5_8_0_41_f0de03505cc349f2/upwork_5.8.0.41_amd64.deb)
  and [published checksum](https://upwork-usw2-desktopapp.upwork.com/binaries/v5_8_0_41_f0de03505cc349f2/upwork_5.8.0.41_amd64.deb.sha256).
  The inspected package SHA-256 was `b2ed1ff34cfcc09cfa9ff472e39443aa999dd773867a57aef6f50798fb257239`.
  This is a reviewed newer build, not a verified claim that it is the latest.
- [Upwork Linux troubleshooting](https://support.upwork.com/hc/en-us/articles/211064108-How-to-troubleshoot-our-desktop-app-Linux)
  documents Wayland screenshot limitations and recommends Xorg.

The integration remains unofficial. Upstream policy and payment-protection
acceptability require confirmation from Upwork; source tests cannot establish it.
