# The ScholarTie API server for production (docker-compose.prod.yml, docs/deploy.md). One
# static Go binary, plus the one-off commands production needs: setrole (the first
# administrator, `deploy/deploy.sh admin`), backfillmaintex and purgecompileoutput
# (docs/deploy.md's after-migration steps). Time zones are embedded (time/tzdata).
# Build from backend/: docker compose -f docker-compose.prod.yml build api.

FROM golang:1.26.11@sha256:dd1390438221f8eeb6ac8d2c298a22a55a7212a09d2e66bee100f6103e036d62 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN for cmd in api setrole backfillmaintex purgecompileoutput; do \
      CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "/out/$cmd" "./cmd/$cmd" || exit 1; \
    done

# Alpine for its CA certificates (OpenAlex, Groq, SMTP, link previews) and wget for the
# healthcheck. Not root.
FROM alpine:3.22@sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f
RUN apk add --no-cache ca-certificates && adduser -D -H -u 10001 api
COPY --from=build /out/ /app/
USER 10001:10001
EXPOSE 8080
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=10s --timeout=5s --start-period=60s --retries=6 \
  CMD wget -q -O /dev/null "http://127.0.0.1:${API_PORT:-8080}/api/v1/health" || exit 1
ENTRYPOINT ["/app/api"]
