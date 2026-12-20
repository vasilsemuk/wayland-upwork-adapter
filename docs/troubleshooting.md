# Troubleshooting

Keep tracking stopped while diagnosing setup/capture. Start with `wayup check`,
read the first FAIL and follow its hint. The check is not a screenshot or a Work
Diary test. Use the same prepared COPY for adapter startup and application launch.

| Problem | Check or action |
| --- | --- |
| Missing desktop/session/dependency | Run inside the logged-in Hyprland session as your normal user. Check the named socket, portal backend or package; do not run the adapter with sudo. |
| Portal capability available but capture fails | Capabilities do not grant permission. Start the adapter, approve a monitor and inspect its explicit capture error. No image is substituted on failure. |
| Selection timeout or denial | Restart and make an explicit selection. Increase consent timeout only if more selection time is needed; do not relax capture-age checks. |
| Launch request refused | Read terminal A. A source/copy change, lost capture or another application instance can invalidate readiness. Quit conflicting Upwork normally; the adapter does not kill it for you. |
| Browser returns to system Upwork | Close all copies and restart the managed flow with its default temporary login handler. Allow the active-copy browser return. |
| Existing session record | It may be live or stale. Inspect process ownership/liveness before any cleanup. Automatic stale-record recovery is not implemented. Never delete an active descriptor or profile to retry. |
| Portal closed or monitor/config changed | Restart and authorize again. Screen-lock/freeze and mixed-monitor behavior remain validation work, not permission-bypass targets. |
| Unknown fingerprint or source/copy mismatch | Preserve the old profile and use a separately reviewed matching copy. Do not edit the allowlist solely to silence the check. |

## Recovery

Once the affected adapter and application have stopped:

```sh
wayup repair login /absolute/path/to/the/affected-copy
```

Keep the private recovery record until restoration succeeds. Recovery does not
require parsing the adapter's TOML file. If concurrent user settings changed,
restoration must preserve those changes rather than overwrite the whole config.

## Runtime warnings

Fontconfig, GTK widget assertions and NVIDIA `ReadPixels` warnings have been
observed in the application/runtime chain. A successful local JPEG after a
warning does not certify every future frame or its server acceptance.

Preserve `FONTCONFIG_FILE` or the existing user Upwork Fontconfig workaround.
Do not disable system font rules, preload replacement libraries, disable GPU
security or add `--no-sandbox` merely to make logs quieter. Reproduce and attribute
warnings per reviewed application/driver version before changing configuration.

The launcher uses the host desktop bus to avoid duplicate private portal services
and Document Portal mount conflicts. Changing that isolation requires new login,
permission and capture tests; do not broaden runtime-directory write access.

For reports, share only the relevant redacted status/error, versions and
reproduction steps. See [privacy](privacy.md), [CONTRIBUTING](../CONTRIBUTING.md)
and the [manual validation plan](manual-validation.md).
