# --- build stage ---
FROM golang:1.26-alpine AS build
WORKDIR /src

# Cache deps first.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# Static, stripped binary. CGO off so it runs on distroless/static.
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/mcp-web ./cmd/mcp-web

# --- runtime stage ---
# distroless/static provides CA certs (needed for HTTPS fetch) and a nonroot
# user (uid 65532); no shell, no package manager — minimal attack surface.
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/mcp-web /mcp-web

ENV PORT=8080
EXPOSE 8080
USER nonroot

HEALTHCHECK --interval=30s --timeout=5s --start-period=3s --retries=3 \
  CMD ["/mcp-web", "-healthcheck"]

ENTRYPOINT ["/mcp-web"]
