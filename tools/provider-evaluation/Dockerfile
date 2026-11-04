# Build only the pinned diagnostic export; the Found Footy application is not an input.
FROM golang:1.26.5-bookworm@sha256:53eeac89074db483fdf0ab3be1df32bf6e47562263d2d0d6baa7f26acb4957dd AS build
WORKDIR /src
ENV GOMEMLIMIT=1536MiB GOMAXPROCS=2 CGO_ENABLED=0
COPY --from=archive / /src/
COPY archive.sha256 normalization.patch schedule.patch access.patch replay.patch cards.patch diagnostics.patch competition-slugs.patch campaign-exit.patch cdn-checkpoint.patch /trial/
RUN test "$(find . ! -type d | wc -l)" -eq "$(wc -l < /trial/archive.sha256)" \
    && sha256sum --check /trial/archive.sha256 \
    && for patch in normalization schedule access replay cards diagnostics competition-slugs campaign-exit cdn-checkpoint; do git apply "/trial/$patch.patch"; done
RUN --mount=type=cache,target=/go/pkg/mod go mod download
RUN --network=none --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go test ./internal/footy ./internal/feedcompare/... ./tools/feed-compare \
    && go vet ./internal/footy ./internal/feedcompare/... ./tools/feed-compare \
    && go build -trimpath -o /feed-compare ./tools/feed-compare

WORKDIR /campaign
COPY campaign/ ./
RUN --network=none CGO_ENABLED=1 go test -race ./... && go vet ./... && go build -trimpath -o /campaign-coordinator .

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /feed-compare /feed-compare
COPY --from=build /campaign-coordinator /campaign-coordinator
USER 1000:1000
WORKDIR /tmp
ENTRYPOINT ["/feed-compare"]
