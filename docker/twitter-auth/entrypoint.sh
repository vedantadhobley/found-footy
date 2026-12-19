#!/usr/bin/env bash
# Start the raw Firefox login terminal, VNC bridge, and cookie-capture service.
set -euo pipefail

# Only a normal Firefox close permits capture to continue on its own.
# Keep the failing child's exit status instead of reporting a working login.
supervise_login() {
    local firefox_pid=$1 auth_pid=$2 exited status=0
    wait -n -p exited "$firefox_pid" "$auth_pid" || status=$?
    if [[ ${exited:-} == "$firefox_pid" && $status == 0 ]]; then
        wait "$auth_pid"
        return $?
    fi
    if [[ ${exited:-} == "$firefox_pid" ]]; then
        printf 'raw Firefox exited unexpectedly: status=%d\n' "$status" >&2
        kill "$auth_pid" 2>/dev/null || true
    else
        kill "$firefox_pid" 2>/dev/null || true
    fi
    return "$status"
}

# Offline tests source only the supervisor, without starting a display.
if [[ ${BASH_SOURCE[0]} != "$0" ]]; then return 0; fi
/usr/local/bin/twitter-auth --check-config

readonly display_number=:99
readonly profile_dir="${TWITTER_AUTH_PROFILE_DIR:-/data/firefox-profile}"
readonly login_url="${TWITTER_AUTH_LOGIN_URL:-https://x.com/i/flow/login}"

mkdir -p "$profile_dir"
rm -f /tmp/.X99-lock /tmp/.X11-unix/X99 2>/dev/null || true

Xvfb "$display_number" -screen 0 1920x1080x24 >/dev/null 2>&1 &
for _ in {1..50}; do
    [[ -S /tmp/.X11-unix/X99 ]] && break
    sleep 0.1
done
[[ -S /tmp/.X11-unix/X99 ]] || {
    printf 'raw Firefox auth failed: Xvfb did not become ready\n' >&2
    exit 1
}

export DISPLAY="$display_number"
export MOZ_CRASHREPORTER_DISABLE=1
export NO_AT_BRIDGE=1

fluxbox >/dev/null 2>&1 &
x11vnc -display "$display_number" -localhost -forever -shared -rfbport 5900 -nopw -bg -q
websockify --web=/usr/share/novnc 6080 localhost:5900 >/dev/null 2>&1 &

firefox-esr --no-remote --new-instance --profile "$profile_dir" "$login_url" \
    >/dev/null 2>&1 &
firefox_pid=$!
/usr/local/bin/twitter-auth &
auth_pid=$!

supervise_login "$firefox_pid" "$auth_pid"
