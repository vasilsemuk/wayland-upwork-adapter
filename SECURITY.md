# Security policy

## Scope

This experimental project handles screen pixels, a private Unix IPC service,
process lifecycle and a temporary user-level browser-return handler. The main
boundaries and limitations are documented in [privacy](docs/privacy.md) and
[architecture](docs/architecture.md). Only reviewed build profiles are eligible
for launch; this is not a guarantee of upstream support or payment protection.

No vulnerability-response SLA or long-term support branch is promised. Maintainers
should assess reports against the current source, not ask reporters to run a
billable tracker or share an account/profile.

## Report privately

Use this repository's **Security → Report a vulnerability** option when private
vulnerability reporting is enabled. Do not file public exploit details, secret
material, real screen contents or account/customer data.

If that option is unavailable, open an issue asking only for a private reporting
channel, without vulnerability details or attachments. Maintainers must arrange a
private channel before requesting a reproduction. No email address or service is
implied by this policy.

A useful private report identifies the affected commit/build, boundary, expected
behavior, minimal nonbillable reproduction and observed impact. Prefer fixtures;
never include login tokens, callback URLs, unsynced work or billing records.

If a credential has already leaked, revoke it through its provider. Removing a
file from the latest commit alone does not remove it from Git history.

## Before publishing

Maintainers should enable private vulnerability reporting and appropriate GitHub
secret scanning/push protection, and review the [publication checklist](docs/publication.md).
These repository settings are not enabled by committing this file.
