#!/usr/bin/env bash
# Expose only the current private dev display to an operator's SSH forward.
set -euo pipefail

command -v socat >/dev/null || { echo "socat is required on the Docker host" >&2; exit 1; }
id=$(docker compose -f docker-compose.dev.yml --profile vnc ps --status running -q twitter-vnc)
[[ $id =~ ^[0-9a-f]{64}$ ]] || { echo "Start the dev login container first" >&2; exit 1; }
target=$(docker inspect --type container --format '{{.Name}} {{join .Config.Entrypoint " "}}{{range .Mounts}}{{if eq .Destination "/config"}} {{.Name}}{{end}}{{end}}' "$id")
if [[ $target != "/found-footy-dev-twitter-vnc /usr/bin/tini -g -- /usr/local/bin/twitter-auth-entrypoint --private-display found-footy-dev-twitter-session" ]]; then
    echo "Refusing an unexpected login container, display or session mount" >&2
    exit 1
fi

umask 077
dir=$(mktemp -d /tmp/found-footy-vnc.XXXXXXXX)
trap 'rmdir "$dir" 2>/dev/null || true' EXIT
printf 'On your workstation: ssh -N -o ExitOnForwardFailure=yes -L 127.0.0.1:6080:%s/display.sock luv\n' "$dir"
printf 'Open http://127.0.0.1:6080/vnc.html and stop both tunnels after closing Firefox.\n'
# Pin the container ID across connections. No host TCP listener or new Caddy route.
socat "UNIX-LISTEN:$dir/display.sock,mode=0600,fork" \
    "EXEC:docker exec -i $id socat STDIO TCP4\:127.0.0.1\:6080"
