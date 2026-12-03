FROM golang:1.27.4-alpine AS build
# PostgreSQL's entrypoint uses gosu 1.20. Rebuild that release with the patched Go runtime.
RUN CGO_ENABLED=0 go install -trimpath github.com/tianon/gosu@v0.0.0-20261025094355-29b939aa5bd4

FROM postgres:17.12-bookworm
RUN apt-get update --error-on=any \
    && apt-get upgrade -y --no-install-recommends \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /go/bin/gosu /usr/local/bin/gosu
