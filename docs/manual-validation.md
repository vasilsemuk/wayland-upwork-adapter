# Manual validation and an agreed nonbillable test

This plan is not permission to start paid tracking. Automated tests do not perform it. Earlier evidence includes user-confirmed login and an in-app screenshot in 5.8.0.35; the new two-step launch flow, 5.8.0.41 and Work Diary need separate runtime evidence.

## Local checks with tracking stopped

1. Stop the timer and quit every Upwork instance normally. Run `make check`, `make all` and `./wayup check` from the checkout.
2. Run `make adapter` in terminal A. Explicitly select one monitor in the system ScreenCast dialog. Wait for `adapter ready; waiting for Upwork launch`; no Upwork window should have started yet.
3. Run `make launch-upwork` from terminal B in the same directory, using the same `CONNECTED` override in both commands if applicable. Confirm the prepared application opens, login returns to that copy, windows behave normally, and the timer remains stopped.
4. Read the capture socket from `active-desktop.json` as shown in README and run `./wayup check capture SOCKET` several times, with pauses of 10 seconds and 3 minutes. Check physical dimensions and that no second consent dialog appears. The command does not save images or visually certify their content.
5. Quit Upwork normally. The adapter should exit, restore its temporary URI handler and clean its runtime directory. Restart both steps and check login persistence. Also test Ctrl+C while waiting before launch; it should clean up without starting Upwork.
6. In a separate stopped-tracker run, revoke sharing using the desktop's ordinary interface if available. Terminal A must report `capture unavailable` without another screenshot request. An already-running Upwork must remain open for safe synchronization/quit; a new request must fail explicitly, without returning a preceding image. Quit, restart and grant permission again. Repeat revocation before `make launch-upwork`: the waiting adapter must exit with an error and application launch must be refused.
7. Repeat with another monitor in a new session. One selected monitor is supported; do not expect an assembled multi-monitor image.
8. Check lock/unlock and an unchanged desktop separately. Record the compositor's actual policy; the adapter has no verified source PTS or dedicated lock-state guarantee. Do not treat identical pixels as proof of a stale frame, or a new connection as proof of freshness.
9. Test monitor removal/addition, scaling changes and configuration reload. The existing session should become invalid and require a restart/consent. Compare JPEG physical dimensions with the selected output rather than just logical coordinates.
10. Test missing IPC, stopping/restarting the adapter, and double launch attempts. The second launch command must never fall back to starting system Upwork. Source/copy mismatch must fail before launch and preserve the signed-in profile.

None of these steps requires Upwork's Start button. Test images used by automated tests are local fixtures and never enter a real Upwork session.

## Agreed nonbillable Work Diary procedure

Use only a procedure that **Upwork and the client have explicitly agreed is nonbillable**, with clear contract, diary and payment conditions. Do not assume a dedicated test mode exists or that setting a zero rate is sufficient. Do not create records in a live paid contract and later delete them as a substitute.

1. Ask Upwork about the screenshot-only local ASAR modification and payment-protection implications. Record the build/fingerprint and agreed scope.
2. Agree how test Work Diary entries can be created and checked without billing. If no such mechanism is available, stop at local validation.
3. In the approved environment, start the adapter, authorize the monitor and launch its copy. Perform only the explicitly agreed tracker action manually; the adapter never starts the timer.
4. Display recognizable, genuine work content without secrets on the selected monitor. Compare the in-app and Work Diary screenshots with that actual output, time and dimensions. `JPEG ready` is insufficient evidence of server acceptance.
5. Repeat for another monitor/scale through a new permission session. Simultaneous multi-monitor delivery is currently unsupported.
6. Manually use ordinary native Wayland applications with the keyboard and mouse, followed by a period with no input. Do not generate synthetic events. Verify actual activity and inactivity in Work Diary; wayup does not read or count those events.
7. Within the approved scope, test revocation/lock and restart. Capture failure must remain visible and an earlier image must not be reported as a new successful request.
8. Stop tracking in Upwork, confirm synchronization and quit the adapter. Record results and limitations without modifying diary/billing data through the adapter.

## Resource measurements

Measure wayup and the Upwork tree separately. Summed RSS can double-count shared pages. For inspection, use `ps -C wayup,upwork,gst-launch-1.0 -o pid,ppid,comm,rss,%cpu`. Its CPU column is a lifetime average; use two CPU-time samples over a fixed interval or `pidstat`, if installed, for idle measurements. Compare waiting-before-launch, running-idle and capture requests. No child GStreamer encoder is expected between requests; the authorized Portal lease remains open.
