# Data and privacy boundaries

Wayup handles genuine screen pixels and application lifecycle. It does not
collect keyboard/mouse activity, input text or key names, or modify tracking,
Work Diary or billing records. Upwork's own behavior is outside this guarantee.

| Data | Handling |
| --- | --- |
| Selected screen | User grants ScreenCast permission through a visible system dialog. One monitor is supplied. No silent consent bypass. |
| PNG/JPEG frame | Validated/converted in RAM and delivered to an owner-checked local client. Not saved by wayup by default. Upwork may store/upload it through its normal behavior. |
| Capture timing | Operation bounds and limitations are reported. Original compositor/PipeWire PTS is unavailable. |
| Runtime metadata | Private sockets and `active-desktop.json` contain paths/process/session information. They are cleaned on normal exit; abnormal termination can leave recovery state. |
| Browser return URI | Forwarded opaquely to the existing application instance; not interpreted as credentials or included in adapter callback logs. Secondary-process output is discarded. |
| URI-handler recovery | `login-handler.json` stores previous user MIME settings and restoration state, not a fabricated account/login response. Keep it private until restoration finishes. |
| Copy profile | Persistent, private and separate from the original profile. It may contain account credentials, cached screenshots or unsynced work created by Upwork. Never delete or publish it automatically. |

The temporary MIME update is formatted in a private staging directory before
Go publishes it to the original resolved configuration target. This preserves
`mimeapps.list` symlinks even when xdg-utils uses replacement-by-rename. Both
before/installed snapshots are saved before publication; detected concurrent
changes cause registration to abort rather than overwrite those edits.

Frame and launch endpoints use owner-only runtime directories, restrictive socket
permissions and peer UID checks. There is no network listener. Another process
running as the same user is not treated as an isolated hostile principal.

The copy has network access for ordinary application use and shares the host
desktop bus. Bubblewrap's private HOME/profile/tmp and read-only mounts do not
turn the application into a fully confined or offline process.

Wayup logs states, errors and image metadata, not frame bytes or input contents.
Primary Upwork output is forwarded to the terminal and can contain private data;
there is no automatic complete log redactor. Before sharing diagnostics, remove
login URLs/tokens, account/customer identifiers, desktop contents, personal paths
and unrelated application details. Do not upload a profile or recovery file.

Source publication ignores generated copies, runtime JSON, raw logs, upstream
packages and developer-specific investigation reports. `make public-check`
checks the candidate source tree for common publication mistakes. It is not an
exhaustive secret scanner and does not replace human/history review.
