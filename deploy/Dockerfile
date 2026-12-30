FROM node:26-bookworm-slim@sha256:91800df00693b328158b9ed5ed77eb28d63afdba500fed37789eed57dc17e214 AS web
WORKDIR /web
RUN npm install --global corepack@0.37.0 && corepack enable
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile --node-linker=hoisted --ignore-scripts
COPY web/ ./
RUN pnpm build && test -s static/index.html

# Empty. A build may bring what Go compiled before: --build-context compiled="$(go env GOCACHE)"
FROM scratch AS compiled

FROM golang:1.27@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS build
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /web/static ./web/static
RUN --mount=type=cache,target=/root/.cache/go-build,from=compiled CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=${VERSION} -X github.com/versatile-sh/mitoshi/internal/mcp.version=${VERSION} -X github.com/versatile-sh/mitoshi/internal/server/governance.buildVersion=${VERSION}" -o /out/mitoshi ./cmd/mitoshi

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
