#!/usr/bin/env bash
# Build and offline-test the diagnostic export in a disposable capped builder.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")"
: "${ESPN_ARCHIVE:?Set ESPN_ARCHIVE to the reviewed replay-source directory}"
test -f "$ESPN_ARCHIVE/go.mod"
trial_hash=$({ sha256sum .dockerignore archive.sha256 normalization.patch schedule.patch access.patch replay.patch cards.patch diagnostics.patch competition-slugs.patch campaign-exit.patch cdn-checkpoint.patch Dockerfile; rg --files campaign -g '*.go' -g go.mod -g go.sum | LC_ALL=C sort | xargs sha256sum; } | sha256sum | cut -c1-16)
trial_image="found-footy-provider-evaluation:$trial_hash"
trial_builder="ff-provider-evaluation-$$"
# Remove only the disposable builder created by this invocation, never a shared builder.
cleanup() { docker buildx rm "$trial_builder" >/dev/null 2>&1 || true; }
docker buildx create --name "$trial_builder" --driver docker-container \
  --driver-opt memory=2g,memory-swap=2g,cpu-period=100000,cpu-quota=200000 >/dev/null
trap cleanup EXIT
docker buildx build --builder "$trial_builder" --progress plain --load \
  --build-context "archive=$ESPN_ARCHIVE" --tag "$trial_image" .
printf 'validated_image=%s\n' "$trial_image"
