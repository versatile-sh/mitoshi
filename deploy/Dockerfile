FROM golang:1.27@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb AS build
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=${VERSION} -X github.com/versatile-sh/versatile-actions/internal/mcp.version=${VERSION}" -o /out/versatile-actions ./cmd/versatile-actions

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS runtime
USER nonroot
EXPOSE 7788
ENTRYPOINT ["/versatile-actions"]
CMD ["server","--config","/etc/versatile-actions/config.json"]

FROM runtime AS prebuilt
ARG BINARY
COPY ${BINARY} /versatile-actions

FROM runtime AS source
COPY --from=build /out/versatile-actions /versatile-actions
