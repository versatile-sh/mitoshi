FROM node:24-bookworm-slim@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8 AS web
WORKDIR /web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile --node-linker=hoisted --ignore-scripts
COPY web/ ./
RUN pnpm build && test -s static/index.html

FROM golang:1.27@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb AS build
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /web/static ./web/static
RUN CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=${VERSION} -X github.com/versatile-sh/mitoshi/internal/mcp.version=${VERSION} -X github.com/versatile-sh/mitoshi/internal/server/governance.buildVersion=${VERSION}" -o /out/mitoshi ./cmd/mitoshi

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS runtime
USER nonroot
EXPOSE 7788
ENTRYPOINT ["/mitoshi"]
CMD ["server","--config","/etc/mitoshi/config.json"]

FROM runtime AS prebuilt
ARG BINARY
COPY ${BINARY} /mitoshi

FROM runtime AS source
COPY --from=build /out/mitoshi /mitoshi
