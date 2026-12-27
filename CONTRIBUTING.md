# Contributing

Keep changes focused and preserve the working Go capture path. The current CLI,
architecture and validation boundaries are documented in [README](README.md) and
[the technical-debt backlog](docs/technical-debt.md).

## Local checks

Use Linux, Go 1.21+, Node and Make. `dbus-run-session` enables private D-Bus tests;
bubblewrap enables one optional kernel mount integration test.

```sh
go mod download
make public-check
make check
make all
```

`make test` and `make check` always run the Node ASAR/bridge contract tests on
synthetic archives, including malformed layouts, fingerprint refusal and IPC
success/failure. They run the unmodified production patcher in an isolated VM
with synthetic profile data; production fingerprints and binaries are unchanged.
No installed Upwork is needed for these mandatory tests.

Tests use private services, fake application launchers and local image fixtures.
They must not start real Upwork, request the user's screen, start tracking or send
data to Upwork. An installed reviewed application enables an optional read-only
ASAR/method contract test; otherwise that test is explicitly skipped.

CI currently tests Go 1.26 and current stable Go; the declared Go 1.21 minimum
is not covered by that matrix. If a hosted runner denies
unprivileged namespaces, CI explicitly skips only the bubblewrap kernel mount
test using `WAYUP_SKIP_BWRAP_INTEGRATION=1`. Keep launcher argument, ownership and
lifecycle tests running. Do not disable host security controls to make tests pass.

## Compatibility changes

Add a build profile only after inspecting a checksum-verified official package.
Do not vendor Upwork binaries, archives, assets or modified copies. Preserve exact
fingerprint enforcement and screenshot-only scope. An offline method test is not
proof of full-app or Work Diary compatibility. Record the evidence level and
follow the [manual validation plan](docs/manual-validation.md).

Do not collect input activity, manufacture frames, replay old images as fresh,
automate billable tracking, edit diary/billing data or bypass permissions and
sandboxing. Ask upstream about acceptable integration rather than claiming
payment protection.

## Reports and changes

Use the bug-report form with reproducible steps and redacted metadata. For
vulnerabilities, follow [SECURITY.md](SECURITY.md). Screenshots, profile folders,
login URLs, customer names and raw application logs do not belong in issues or
pull requests. A small synthetic image is fine only as an explicitly local test
fixture; never feed it into a live application session.

Original contributions use the existing MIT license. Preserve third-party
notices and verify licensing before copying any external implementation. Do not
submit proprietary application code beyond minimal reviewed interoperability
markers; discuss substantial upstream-derived material before including it.
