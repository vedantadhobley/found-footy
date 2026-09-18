#!/usr/bin/env bash
# Run the separately approved one-fixture operation without printing worker secrets.
set -euo pipefail
if [[ $# != 2 || ( "$1" != --prepare && "$1" != --recover ) || ! -f "$2" ]]; then
    printf 'usage: %s --prepare|--recover /absolute/path/to/repair-barcelona\n' "$0" >&2
    exit 2
fi
repair_binary=$(realpath "$2")
worker=found-footy-prod-worker-1
image=$(docker inspect "$worker" --format '{{.Config.Image}}')
if [[ "$image" != found-footy-worker:abfea7a23a7d08acf8ffe4c9ef47cae94613c110 ]]; then
    printf 'reviewed worker release changed; aborting\n' >&2
    exit 1
fi
mode="$1"
name=found-footy-barcelona-prepare-20260917
options=(--rm)
if [[ "$mode" == --recover ]]; then
    name=found-footy-barcelona-recovery-20260917
    options=(-d -v /var/run/docker.sock:/var/run/docker.sock:ro)
fi
# Docker reads the selected environment from an anonymous pipe. No secret file or stdout dump.
docker run "${options[@]}" --name "$name" --network "container:$worker" \
    --memory 256m --cpus 1 --read-only --tmpfs /tmp:rw,size=16m \
    --env-file <(docker inspect "$worker" --format '{{json .Config.Env}}' |
        jq -r '.[] | select(test("^(PG_DSN|TEMPORAL_HOSTPORT|TEMPORAL_NAMESPACE|TEMPORAL_TASK_QUEUE|NATS_URL|FIREFOXFLEET_[A-Z_]+)="))') \
    -e GOMEMLIMIT=128MiB -e GOMAXPROCS=2 \
    -v "$repair_binary:/repair:ro" golang:1.25.11-bookworm /repair "$mode"
