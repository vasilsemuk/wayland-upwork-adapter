#!/usr/bin/env bash
# Explicit online mode. Uses a separate real profile and the ordinary patch.
set -eu
if [ "$#" -ne 3 ] && [ "$#" -ne 5 ]; then
  printf '%s\n' 'usage: run-connected.sh ABSOLUTE_COPY_DIR ABSOLUTE_HELPER ABSOLUTE_SOCKET [--callback URI]' >&2
  exit 2
fi
copy_dir=$(realpath -e -- "$1")
helper_path=$(realpath -e -- "$2")
socket_path=$3
callback_args=()
if [ "$#" -eq 5 ]; then
  [ "$4" = --callback ] || { printf '%s\n' 'invalid callback invocation' >&2; exit 2; }
  callback_args=(-- "$5")
fi
session_tmp=$(dirname -- "$socket_path")/desktop-tmp
[ -d "$session_tmp" ] || { printf '%s\n' 'active connected desktop session is missing; restart make upwork' >&2; exit 1; }
[ -n "${WAYUP_HOST_BUS_ADDRESS:-}" ] || { printf '%s\n' 'host desktop bus address missing' >&2; exit 1; }
case "$socket_path" in /*) ;; *) printf '%s\n' 'socket must be an absolute path' >&2; exit 2;; esac
[ -x "$helper_path" ] && [ -S "$socket_path" ] || { printf '%s\n' 'helper must be executable and socket must exist' >&2; exit 1; }
script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
node "$script_dir/verify.js" "$copy_dir"
node - "$copy_dir/manifest.json" <<'JS'
const fs=require('fs');const m=JSON.parse(fs.readFileSync(process.argv[2],'utf8'));
if(m.connected!==true||m.diagnostic!==false)throw Error('online launcher requires a --connected copy with no diagnostic hook');
JS
# Make only Upwork windows float. Use a runtime rule so applying it never
# reloads monitor configuration or invalidates the authorized capture session.
if [ "${#callback_args[@]}" -eq 0 ] && [ -n "${HYPRLAND_INSTANCE_SIGNATURE:-}" ]; then
  if ! hyprctl eval "$(cat "$script_dir/upwork-windows.lua")" >/dev/null; then
    printf '%s\n' 'Unable to apply Upwork floating-window rule; continuing with compositor defaults.' >&2
  fi
fi
font_file=${FONTCONFIG_FILE:-"$HOME/.config/upwork/fonts.conf"}
font_args=()
if [ -f "$font_file" ]; then font_args=(--ro-bind "$font_file" /tmp/upwork-fonts.conf --setenv FONTCONFIG_FILE /tmp/upwork-fonts.conf); fi
# GTK/dconf needs a writable runtime cache. Bind only a private replacement
# over dconf, keeping the rest of the host runtime read-only.
dconf_args=()
if [ -n "${XDG_RUNTIME_DIR:-}" ] && [ -d "$XDG_RUNTIME_DIR/dconf" ]; then
  mkdir -m700 -p -- "$session_tmp/dconf"
  dconf_args=(--bind "$session_tmp/dconf" "$XDG_RUNTIME_DIR/dconf")
fi
printf '%s\n' 'Experimental connected copy: network enabled; separate profile; no automatic login or timer.' >&2
# Network is inherited intentionally. Keep the existing Chrome sandbox and
# isolate the real home/profile. The app directory remains read-only in use.
# Use the existing desktop bus: a private dbus-run-session would auto-start
# duplicate portals and collide with the host Document Portal's FUSE mount.
exec bwrap --unshare-pid --die-with-parent --ro-bind / / --proc /proc --dev /dev \
  --unsetenv WAYUP_LAB_DIAGNOSTIC --unsetenv WAYUP_LAB_DIAGNOSTIC_MODULE --unsetenv ELECTRON_RUN_AS_NODE \
  --bind "$session_tmp" /tmp --dir /tmp/upwork-app --ro-bind "$copy_dir/app" /tmp/upwork-app \
  --dir /tmp/upwork-profile --bind "$copy_dir/profile" /tmp/upwork-profile \
  --ro-bind "$copy_dir/wayup" /tmp/wayup-browser \
  --dir /tmp/wayup-bin --ro-bind "$script_dir/xdg-open" /tmp/wayup-bin/xdg-open \
  --setenv PATH "/tmp/wayup-bin:$PATH" --setenv WAYUP_HOST_BUS_ADDRESS "$WAYUP_HOST_BUS_ADDRESS" \
  --setenv DBUS_SESSION_BUS_ADDRESS "$WAYUP_HOST_BUS_ADDRESS" \
  --ro-bind "$helper_path" /tmp/wayup-helper "${font_args[@]}" "${dconf_args[@]}" --tmpfs "$HOME" \
  --setenv HOME /tmp/upwork-profile --setenv XDG_CONFIG_HOME /tmp/upwork-profile/config \
  --setenv XDG_DATA_HOME /tmp/upwork-profile/data --setenv XDG_CACHE_HOME /tmp/upwork-profile/cache \
  --setenv WAYUP_LAB_HELPER /tmp/wayup-helper --setenv WAYUP_LAB_SOCKET "$socket_path" \
  --chdir /tmp/upwork-app -- /tmp/upwork-app/upwork --ozone-platform=wayland "${callback_args[@]}"
