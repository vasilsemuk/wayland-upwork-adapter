#!/bin/sh
# Select this executable in the browser's external-application chooser.
set -eu
copy_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
exec "$copy_dir/wayup" upwork-callback "$copy_dir" "$@"
