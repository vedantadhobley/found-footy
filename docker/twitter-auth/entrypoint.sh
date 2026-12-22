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

# A private display never listens on a container interface. Reject typos
# rather than opening the legacy listener with a malformed option.
display_listener() {
    case "$#:${1:-}" in
        0:) printf '%s\n' 6080 ;;
        1:--private-display) printf '%s\n' 127.0.0.1:6080 ;;
        *) printf 'invalid display option\n' >&2; return 2 ;;
    esac
}

# The private terminal cannot publish a prior profile while Firefox starts.
# Only a clean browser exit hands the profile to the capture service.
finish_private_login() {
    local browser=$1 bridge=$2 exited status=0
    wait -n -p exited "$browser" "$bridge" || status=$?
    if [[ ${exited:-} != "$browser" ]]; then
        kill "$browser" 2>/dev/null || true
        printf 'private display exited before Firefox closed\n' >&2
        return 1
    fi
    kill "$bridge" 2>/dev/null || true
    wait "$bridge" 2>/dev/null || true
    return "$status"
}

# Offline tests source only the supervisor, without starting a display.
if [[ ${BASH_SOURCE[0]} != "$0" ]]; then return 0; fi
listener=$(display_listener "$@")
/usr/local/bin/twitter-auth --check-config

readonly display_number=:99
readonly profile_dir="${TWITTER_AUTH_PROFILE_DIR:-/data/firefox-profile}"
readonly login_url="${TWITTER_AUTH_LOGIN_URL:-https://x.com/i/flow/login}"

mkdir -p "$profile_dir"
rm -f /tmp/.X99-lock /tmp/.X11-unix/X99 2>/dev/null || true

Xvfb "$display_number" -screen 0 1920x1080x24 >/dev/null 2>&1 &
display_pid=$!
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
websockify --web=/usr/share/novnc "$listener" 127.0.0.1:5900 >/dev/null 2>&1 &
bridge_pid=$!

firefox-esr --no-remote --new-instance --profile "$profile_dir" "$login_url" \
    >/dev/null 2>&1 &
firefox_pid=$!
if [[ $listener == 127.0.0.1:6080 ]]; then
    finish_private_login "$firefox_pid" "$bridge_pid"
    # Closing X also disconnects any established VNC clients. The capture
    # service only needs the on-disk profile, never the display.
    kill "$display_pid" 2>/dev/null || true
    wait "$display_pid" 2>/dev/null || true
    exec /usr/local/bin/twitter-auth
fi
/usr/local/bin/twitter-auth &
auth_pid=$!

supervise_login "$firefox_pid" "$auth_pid"
