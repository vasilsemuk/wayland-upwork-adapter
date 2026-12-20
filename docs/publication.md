# Publication checklist

This repository is prepared as experimental source, not a release of Upwork or a
certification for paid tracking. Publishing or changing repository settings is a
separate maintainer action; local preparation does not push, rewrite history or
enable GitHub features automatically.

## Source boundaries

- [ ] Review `git status`, the intended commit and all reachable Git history.
      Check author identity/email and historical machine-specific paths as well
      as credentials. Editing the latest tree does not erase older content.
- [ ] Run `make public-check` and `node tools/check-public.js --history`.
      The guard checks common formats and forbidden data paths, not all possible
      secrets. Complete the provider scanning and human review too.
- [ ] Never add `.upwork-*`, accounts/profiles, runtime/recovery JSON, real
      screenshots, logs, upstream packages/archives/executables or modified app
      copies, even with `git add -f`.
- [ ] Keep local investigation reports outside the curated public docs list.
      Review any intentional new docs/assets and their metadata before extending
      `.gitignore` and the publication guard.
- [ ] Preserve the MIT license and dependency texts/notices. Do not copy external
      implementations without license review or imply that MIT covers Upwork.

## Checks and claims

```sh
go mod verify
make public-check
make check
make all
```

- [ ] Verify a clean source snapshot builds/tests without local copies/profiles.
- [ ] Verify staged installation contains runtime scripts, profiles, docs and
      dependency licenses, but no upstream application or private reports.
- [ ] Record skips explicitly. Generic CI does not contain Upwork/Wayland and
      cannot prove real capture, login, activity or Work Diary behavior.
- [ ] Keep exact-build evidence in sync with profiles. 5.8.0.41 is offline-only
      evidence until a full application test is performed.
- [ ] Run the [manual plan](manual-validation.md) separately, with explicit screen
      permission and an agreed nonbillable boundary. Never automate live tracking
      in CI or manufacture diary records to demonstrate compatibility.

## GitHub setup before opening the repository

- [ ] Review the remote owner/name and the Go module path. The current module and
      clone instructions use `github.com/vasilsemuk/wayland-upwork-adapter`.
- [ ] Enable private vulnerability reporting and establish a working contact
      route described in [SECURITY.md](../SECURITY.md).
- [ ] Review available secret scanning and push protection. These are repository
      settings, not enabled by a workflow file. See [GitHub's push-protection
      documentation](https://docs.github.com/en/code-security/concepts/secret-security/push-protection).
- [ ] Require CI/review for the default branch as appropriate. CI tokens have
      read-only repository access; do not add secrets or use `pull_request_target`
      to execute untrusted contribution code.
- [ ] After publication, inspect the first hosted CI run. Local YAML/action checks
      are not proof that the hosted workflow ran or that external services passed.
- [ ] Do not advertise a binary/package release until its clean install and
      corresponding runtime evidence have been reviewed.

## CI scope

CI checks public source boundaries, formatting, module integrity, race tests,
vet, build and staged installation on Linux with minimum/current Go. Actions
are pinned to reviewed commits and Dependabot proposes updates. An unavailable
bubblewrap kernel namespace causes only that explicitly optional integration
test to skip; host security controls are not weakened. No screenshot dialog,
account or real Upwork process is required.

Keep release evidence precise: source checks, isolated fixtures, authorized local
pixels, full application and Work Diary are separate levels of proof.
